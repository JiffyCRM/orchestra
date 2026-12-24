package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// CreateField is a thin pass-through: gate on organization membership,
// then create the field via the entity service. The entity service owns
// validation (name uniqueness, field type rules, etc.) and audit.
// Inputs: ctx carrying x-user-id, organization_id, entity_id, name,
// display_name, description, field_type, flags, options. Output: the
// created field.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) CreateField(ctx context.Context, req *orchestrav1.CreateFieldRequest) (*orchestrav1.CreateFieldResponse, error) {
	const movement = "CreateField"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetEntityId()) == "" {
		s.logRejected(ctx, movement, "invalid_entity_id")
		return nil, status.Error(codes.InvalidArgument, "entity_id is required")
	}
	if strings.TrimSpace(req.GetName()) == "" {
		s.logRejected(ctx, movement, "invalid_name")
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "entity.CreateField", "organization_id", orgID, "entity_id", req.GetEntityId(), "name", req.GetName())
	start := time.Now()
	field, err := s.Entities.CreateField(callCtx, &entityv1.CreateFieldRequest{
		OrganizationId:    orgID,
		EntityId:          req.GetEntityId(),
		Name:              req.GetName(),
		DisplayName:       req.GetDisplayName(),
		Description:       req.GetDescription(),
		FieldType:         entityFieldType(req.GetFieldType()),
		IsRequired:        req.GetIsRequired(),
		IsUnique:          req.GetIsUnique(),
		IsSensitive:       req.GetIsSensitive(),
		EnumOptions:       req.GetEnumOptions(),
		ReferenceEntityId: req.GetReferenceEntityId(),
		SortOrder:         req.GetSortOrder(),
		IsAgentic:         req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "entity.CreateField", start, err)
		return nil, err
	}
	if field == nil {
		err := status.Error(codes.Internal, "entity service returned no field")
		s.logMovementFailure(ctx, movement, "entity.CreateField", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.CreateField", start)

	return &orchestrav1.CreateFieldResponse{Field: MapFieldDefinition(field.GetField())}, nil
}

// entityFieldType converts the UI label to the proto FieldType enum name.
// Input: the UI label (e.g. "text", "enum"). Output: the proto enum name
// (e.g. "FIELD_TYPE_TEXT"), or the input unchanged when unknown.
func entityFieldType(label string) entityv1.FieldType {
	switch label {
	case "text":
		return entityv1.FieldType_FIELD_TYPE_TEXT
	case "number":
		return entityv1.FieldType_FIELD_TYPE_NUMBER
	case "enum":
		return entityv1.FieldType_FIELD_TYPE_ENUM
	case "boolean":
		return entityv1.FieldType_FIELD_TYPE_BOOLEAN
	case "date":
		return entityv1.FieldType_FIELD_TYPE_DATE
	case "datetime":
		return entityv1.FieldType_FIELD_TYPE_DATETIME
	case "reference":
		return entityv1.FieldType_FIELD_TYPE_REFERENCE
	case "email":
		return entityv1.FieldType_FIELD_TYPE_EMAIL
	case "phone":
		return entityv1.FieldType_FIELD_TYPE_PHONE
	case "url":
		return entityv1.FieldType_FIELD_TYPE_URL
	default:
		return entityv1.FieldType_FIELD_TYPE_TEXT
	}
}
