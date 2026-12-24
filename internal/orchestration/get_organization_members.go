package orchestration

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// Capability codes for the members screen (same codes the UI checks).
const (
	permMembersManage = "org.members.manage"
	permRolesAssign   = "org.roles.assign"
)

// GetOrganizationMembers serves the members screen in one RPC: org gate
// (sequential), then ListMembers + one batched CheckPermissions
// concurrently. Profile resolution is pipelined inside the ListMembers
// leg (it depends only on the member list, not on capabilities), so it
// overlaps the capability check instead of waiting for it.
// Capability failures degrade to false and profile failures to empty
// name/avatar — the same best-effort semantics as the UI BFF today;
// membership still enforces org.members.read on ListMembers itself.
// Inputs: ctx carrying x-user-id and organization_id. Output: members
// with profile enrichment, capability flags, and current user id.
// Errors: Unauthenticated, InvalidArgument, NotFound (org not the
// caller's), otherwise the failing leg's downstream code.
func (s *Service) GetOrganizationMembers(ctx context.Context, req *orchestrav1.GetOrganizationMembersRequest) (*orchestrav1.GetOrganizationMembersResponse, error) {
	const movement = "GetOrganizationMembers"

	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	var members []*membershipv1.Member
	var profiles map[string]*orchestrav1.UserProfile
	var canManage, canAssign bool

	legs := []movementCall{
		{
			name: "membership.ListMembers",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.ListMembers", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.ListMembers(ctx, &membershipv1.ListMembersRequest{OrganizationId: orgID})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.ListMembers", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.ListMembers", start, err)
					return err
				}
				members = resp.GetMembers()
				s.logMovementSuccess(ctx, movement, "membership.ListMembers", start, "result_count", len(members))
				// Pipeline: resolve profiles now, overlapping the
				// capability leg, instead of after the fan-out joins.
				ids := make([]string, 0, len(members))
				for _, member := range members {
					if member != nil {
						ids = append(ids, member.GetInternalId())
					}
				}
				profiles = s.resolveProfiles(ctx, movement, ids)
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
					Permissions:    []string{permMembersManage, permRolesAssign},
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
				canManage = results[permMembersManage]
				canAssign = results[permRolesAssign]
				s.logMovementSuccess(ctx, movement, "membership.CheckPermissions", start)
				return nil
			},
		},
	}
	if err := runIndependent(callCtx, legs...); err != nil {
		return nil, err
	}

	mapped := make([]*orchestrav1.Member, 0, len(members))
	for _, member := range members {
		if mappedMember := MapMember(member, profiles[member.GetInternalId()]); mappedMember != nil {
			mapped = append(mapped, mappedMember)
		}
	}

	return &orchestrav1.GetOrganizationMembersResponse{
		Members:          mapped,
		CanManageMembers: canManage,
		CanAssignRoles:   canAssign,
		CurrentUserId:    callerID.String(),
	}, nil
}
