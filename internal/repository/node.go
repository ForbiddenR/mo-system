package repository

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	v1 "github.com/ForbiddenR/mo-system/api/v1"
	"github.com/ForbiddenR/mo-system/internal/database"
	"github.com/jackc/pgx/v5"
)

// NodeRepository uses the transaction in the caller's context when present.
type NodeRepository struct {
	db database.DBTX
}

func NewNodeRepository(db database.DBTX) *NodeRepository {
	return &NodeRepository{db: db}
}

const nodeColumns = `
	n.uid, n.name, n.labels, n.annotations, n.resource_version, n.generation,
	n.created_at, n.updated_at, n.deletion_time, n.unschedulable,
	n.phase, n.addresses, n.node_info, n.runtimes, n.conditions, n.last_heartbeat_time,
	n.reserved_cpu_milli, n.reserved_memory_bytes, n.reserved_disk_bytes, n.reserved_gpu,
	n.capacity_cpu_milli, n.capacity_memory_bytes, n.capacity_disk_bytes, n.capacity_gpu,
	n.allocatable_cpu_milli, n.allocatable_memory_bytes, n.allocatable_disk_bytes, n.allocatable_gpu,
	n.usage_cpu_milli, n.usage_memory_bytes, n.usage_disk_bytes, n.usage_gpu`

// A newly assigned node UID has no allocations.
const createNodeSQL = `
	INSERT INTO public.nodes AS n (
		uid, name, labels, annotations, unschedulable,
		addresses, node_info, runtimes, conditions, last_heartbeat_time,
		reserved_cpu_milli, reserved_memory_bytes, reserved_disk_bytes, reserved_gpu,
		capacity_cpu_milli, capacity_memory_bytes, capacity_disk_bytes, capacity_gpu,
		usage_cpu_milli, usage_memory_bytes, usage_disk_bytes, usage_gpu
	) VALUES (
		$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
		$11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22
	) RETURNING ` + nodeColumns + `, 0::bigint, 0::bigint, 0::bigint, 0::bigint`

// PostgreSQL checks the range of each numeric sum when casting it to bigint.
const selectNodeSQL = `
	SELECT ` + nodeColumns + `, a.cpu_milli, a.memory_bytes, a.disk_bytes, a.gpu
	FROM public.nodes AS n
	CROSS JOIN LATERAL (
		SELECT COALESCE(SUM(cpu_milli), 0)::bigint AS cpu_milli,
		       COALESCE(SUM(memory_bytes), 0)::bigint AS memory_bytes,
		       COALESCE(SUM(disk_bytes), 0)::bigint AS disk_bytes,
		       COALESCE(SUM(gpu), 0)::bigint AS gpu
		FROM public.allocations
		WHERE node_uid = n.uid AND phase IN ('Reserved', 'Bound', 'Releasing')
	) AS a`

// Create registers a Pending node. The caller supplies a fresh UID, while
// versions, lifecycle timestamps and resource accounting are server-managed.
func (r *NodeRepository) Create(ctx context.Context, node *v1.Node) (*v1.Node, error) {
	if node == nil {
		return nil, fmt.Errorf("node is required: %w", ErrConstraintViolation)
	}
	m, s := node.Metadata, node.Status
	reserved, capacity, usage := node.Spec.Reserved, s.Resources.Capacity, s.Resources.Usage
	conditions := slices.Clone(s.Conditions)
	for i := range conditions {
		conditions[i].LastTransitionTime = dbTime(conditions[i].LastTransitionTime)
	}
	return scanNode(database.Executor(ctx, r.db).QueryRow(ctx, createNodeSQL,
		m.UID, m.Name, nonNilMap(m.Labels), nonNilMap(m.Annotations), node.Spec.Unschedulable,
		nonNilSlice(s.Addresses), s.NodeInfo, nonNilSlice(s.Runtimes), nonNilSlice(conditions), dbTimePtr(s.LastHeartbeatTime),
		reserved.CPUMilli, reserved.MemoryBytes, reserved.DiskBytes, reserved.GPU,
		capacity.CPUMilli, capacity.MemoryBytes, capacity.DiskBytes, capacity.GPU,
		usage.CPUMilli, usage.MemoryBytes, usage.DiskBytes, usage.GPU,
	))
}

func (r *NodeRepository) GetByUID(ctx context.Context, uid uuid.UUID) (*v1.Node, error) {
	return scanNode(database.Executor(ctx, r.db).QueryRow(ctx, selectNodeSQL+" WHERE n.uid = $1", uid))
}

func (r *NodeRepository) GetByName(ctx context.Context, name string) (*v1.Node, error) {
	return scanNode(database.Executor(ctx, r.db).QueryRow(ctx, selectNodeSQL+" WHERE n.name = $1", name))
}

func scanNode(row pgx.Row) (*v1.Node, error) {
	n := &v1.Node{APIVersion: "compute/v1", Kind: "Node"}
	m, s := &n.Metadata, &n.Status
	dest := []any{
		&m.UID, &m.Name, &m.Labels, &m.Annotations, &m.ResourceVersion, &m.Generation,
		&m.CreatedAt, &m.UpdatedAt, &m.DeletionTime, &n.Spec.Unschedulable,
		&s.Phase, &s.Addresses, &s.NodeInfo, &s.Runtimes, &s.Conditions, &s.LastHeartbeatTime,
	}
	dest = append(dest, resourceScanDest(&n.Spec.Reserved)...)
	dest = append(dest, resourceScanDest(&s.Resources.Capacity)...)
	dest = append(dest, resourceScanDest(&s.Resources.Allocatable)...)
	dest = append(dest, resourceScanDest(&s.Resources.Usage)...)
	dest = append(dest, resourceScanDest(&s.Resources.Allocated)...)
	if err := row.Scan(dest...); err != nil {
		return nil, translateError(err)
	}
	m.CreatedAt, m.UpdatedAt = dbTime(m.CreatedAt), dbTime(m.UpdatedAt)
	m.DeletionTime, s.LastHeartbeatTime = dbTimePtr(m.DeletionTime), dbTimePtr(s.LastHeartbeatTime)
	for i := range s.Conditions {
		s.Conditions[i].LastTransitionTime = dbTime(s.Conditions[i].LastTransitionTime)
	}
	return n, nil
}
