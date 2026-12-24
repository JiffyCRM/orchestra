package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// Capability codes for the records screen (same codes the UI checks).
const (
	permRecordUpdate = "record.update"
	permRecordDelete = "record.delete"
)

// GetOrganizationRecords serves the records screen in one RPC: org gate
// (sequential), then ListRecords + one batched CheckPermissions
// concurrently. Capability failures degrade to false; the record service
// still enforces its own permissions per operation.
// Inputs: ctx carrying x-user-id and organization_id, entity_definition_id,
// optional filters/sort/pagination. Output: records, total count, and
// capability flags. Errors: Unauthenticated, InvalidArgument, NotFound
// (org not the caller's), otherwise the failing leg's downstream code.
func (s *Service) GetOrganizationRecords(ctx context.Context, req *orchestrav1.GetOrganizationRecordsRequest) (*orchestrav1.GetOrganizationRecordsResponse, error) {
	const movement = "GetOrganizationRecords"

	_, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetEntityDefinitionId()) == "" {
		s.logRejected(ctx, movement, "invalid_entity_definition_id")
		return nil, status.Error(codes.InvalidArgument, "entity_definition_id must be a valid UUID")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	var records []*recordv1.Record
	var totalCount int32
	var canUpdate, canDelete bool

	limit := req.GetLimit()
	if limit <= 0 {
		limit = 50
	}
	offset := req.GetOffset()
	if offset < 0 {
		offset = 0
	}

	var filters []*recordv1.Filter
	for _, f := range req.GetFilters() {
		filters = append(filters, &recordv1.Filter{
			Field: f.GetField(),
			Op:    f.GetOp(),
			Value: f.GetValue(),
		})
	}
	var sorts []*recordv1.Sort
	for _, srt := range req.GetSort() {
		sorts = append(sorts, &recordv1.Sort{
			Field:     srt.GetField(),
			Direction: srt.GetDirection(),
		})
	}

	legs := []movementCall{
		{
			name: "record.ListRecords",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "record.ListRecords", "organization_id", orgID, "entity_definition_id", req.GetEntityDefinitionId())
				start := time.Now()
				resp, err := s.Records.ListRecords(ctx, &recordv1.ListRecordsRequest{
					OrganizationId:     orgID,
					EntityDefinitionId: req.GetEntityDefinitionId(),
					Filters:            filters,
					Sort:               sorts,
					Limit:              limit,
					Offset:             offset,
				})
				if err != nil {
					s.logMovementFailure(ctx, movement, "record.ListRecords", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "record service returned no response")
					s.logMovementFailure(ctx, movement, "record.ListRecords", start, err)
					return err
				}
				records = resp.GetRecords()
				totalCount = resp.GetTotalCount()
				s.logMovementSuccess(ctx, movement, "record.ListRecords", start, "result_count", len(records))
				return nil
			},
		},
		{
			name: "membership.CheckPermissions",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.CheckPermissions", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.CheckPermissions(ctx, &membershipv1.CheckPermissionsRequest{
					OrganizationId: orgID,
					Permissions:    []string{permRecordUpdate, permRecordDelete},
				})
				if err != nil {
					// Best-effort capability flags (UI parity): log, report false.
					s.logMovementFailure(ctx, movement, "membership.CheckPermissions", start, err)
					return nil
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.CheckPermissions", start, err)
					return nil
				}
				results := resp.GetResults()
				canUpdate = results[permRecordUpdate]
				canDelete = results[permRecordDelete]
				s.logMovementSuccess(ctx, movement, "membership.CheckPermissions", start)
				return nil
			},
		},
	}
	if err := runIndependent(callCtx, legs...); err != nil {
		return nil, err
	}

	mapped := make([]*orchestrav1.Record, 0, len(records))
	for _, r := range records {
		if mappedRecord := MapRecord(r); mappedRecord != nil {
			mapped = append(mapped, mappedRecord)
		}
	}

	return &orchestrav1.GetOrganizationRecordsResponse{
		Records:          mapped,
		TotalCount:       totalCount,
		CanUpdateRecords: canUpdate,
		CanDeleteRecords: canDelete,
	}, nil
}
