package orchestration

import (
	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// MapUserProfile converts a user-service profile to orchestra.v1.
// Input: the downstream user (may be nil). Output: the mapped profile, or
// nil for a nil input.
func MapUserProfile(user *userv1.User) *orchestrav1.UserProfile {
	if user == nil {
		return nil
	}
	return &orchestrav1.UserProfile{
		InternalId: user.GetInternalId(),
		Name:       user.GetName(),
		AvatarUrl:  user.GetAvatarUrl(),
		CreatedAt:  user.GetCreatedAt(),
		UpdatedAt:  user.GetUpdatedAt(),
	}
}

// MapOrganizations converts membership organizations to orchestra.v1,
// dropping nil entries and preserving order.
// Input: the downstream organization list (may be nil). Output: the mapped
// list (empty, never nil, for a nil/empty input).
func MapOrganizations(orgs []*membershipv1.Organization) []*orchestrav1.Organization {
	mapped := make([]*orchestrav1.Organization, 0, len(orgs))
	for _, org := range orgs {
		if org == nil {
			continue
		}
		mapped = append(mapped, &orchestrav1.Organization{
			OrganizationId: org.GetOrganizationId(),
			Name:           org.GetName(),
			Slug:           org.GetSlug(),
			Status:         org.GetStatus(),
			CreatedAt:      org.GetCreatedAt(),
			UpdatedAt:      org.GetUpdatedAt(),
		})
	}
	return mapped
}

// MapRole converts a membership role to orchestra.v1.
// Input: the downstream role (may be nil). Output: mapped role or nil.
func MapRole(role *membershipv1.Role) *orchestrav1.Role {
	if role == nil {
		return nil
	}
	return &orchestrav1.Role{
		RoleId:         role.GetRoleId(),
		OrganizationId: role.GetOrganizationId(),
		Name:           role.GetName(),
		Position:       role.GetPosition(),
		IsEveryone:     role.GetIsEveryone(),
		IsDefault:      role.GetIsDefault(),
		Color:          role.GetColor(),
		Hoist:          role.GetHoist(),
		Mentionable:    role.GetMentionable(),
		Permissions:    role.GetPermissions(),
		CreatedAt:      role.GetCreatedAt(),
		UpdatedAt:      role.GetUpdatedAt(),
	}
}

// MapRoles converts membership roles, dropping nil entries.
// Input: downstream roles. Output: mapped roles in order.
func MapRoles(roles []*membershipv1.Role) []*orchestrav1.Role {
	mapped := make([]*orchestrav1.Role, 0, len(roles))
	for _, role := range roles {
		if mappedRole := MapRole(role); mappedRole != nil {
			mapped = append(mapped, mappedRole)
		}
	}
	return mapped
}

// MapMember converts a membership member, attaching the resolved profile
// name/avatar (empty when profile is nil/unresolved).
// Inputs: downstream member (may be nil) and resolved profile (may be nil).
// Output: mapped member or nil.
func MapMember(member *membershipv1.Member, profile *orchestrav1.UserProfile) *orchestrav1.Member {
	if member == nil {
		return nil
	}
	mapped := &orchestrav1.Member{
		OrganizationId:  member.GetOrganizationId(),
		InternalId:      member.GetInternalId(),
		Status:          member.GetStatus(),
		JoinedAt:        member.GetJoinedAt(),
		Roles:           MapRoles(member.GetRoles()),
		HighestPosition: member.GetHighestPosition(),
		CreatedAt:       member.GetCreatedAt(),
		UpdatedAt:       member.GetUpdatedAt(),
	}
	if profile != nil {
		mapped.Name = profile.GetName()
		mapped.AvatarUrl = profile.GetAvatarUrl()
	}
	return mapped
}

// MapPermission converts a catalogue permission to orchestra.v1.
// Input: the downstream permission (may be nil). Output: mapped or nil.
func MapPermission(permission *membershipv1.Permission) *orchestrav1.Permission {
	if permission == nil {
		return nil
	}
	return &orchestrav1.Permission{
		PermissionId: permission.GetPermissionId(),
		Code:         permission.GetCode(),
		Description:  permission.GetDescription(),
	}
}

// MapPermissions converts catalogue permissions, dropping nil entries.
// Input: downstream permissions. Output: mapped permissions in order.
func MapPermissions(permissions []*membershipv1.Permission) []*orchestrav1.Permission {
	mapped := make([]*orchestrav1.Permission, 0, len(permissions))
	for _, permission := range permissions {
		if mappedPermission := MapPermission(permission); mappedPermission != nil {
			mapped = append(mapped, mappedPermission)
		}
	}
	return mapped
}

// MapEntityDefinition converts an entity definition, deliberately
// dropping created_by (internal IDs are not exposed to the browser).
// Input: the downstream definition (may be nil). Output: mapped or nil.
func MapEntityDefinition(entity *entityv1.EntityDefinition) *orchestrav1.EntityDefinition {
	if entity == nil {
		return nil
	}
	return &orchestrav1.EntityDefinition{
		Id:             entity.GetId(),
		OrganizationId: entity.GetOrganizationId(),
		Name:           entity.GetName(),
		DisplayName:    entity.GetDisplayName(),
		Description:    entity.GetDescription(),
		IsDefault:      entity.GetIsDefault(),
		CreatedAt:      entity.GetCreatedAt(),
		UpdatedAt:      entity.GetUpdatedAt(),
	}
}

// MapFieldDefinition converts a field definition, rendering field_type
// as the UI label and dropping created_by.
// Input: the downstream definition (may be nil). Output: mapped or nil.
func MapFieldDefinition(field *entityv1.FieldDefinition) *orchestrav1.FieldDefinition {
	if field == nil {
		return nil
	}
	return &orchestrav1.FieldDefinition{
		Id:                field.GetId(),
		EntityId:          field.GetEntityId(),
		OrganizationId:    field.GetOrganizationId(),
		Name:              field.GetName(),
		DisplayName:       field.GetDisplayName(),
		Description:       field.GetDescription(),
		FieldType:         MapFieldTypeLabel(field.GetFieldType()),
		IsRequired:        field.GetIsRequired(),
		IsUnique:          field.GetIsUnique(),
		IsSensitive:       field.GetIsSensitive(),
		IsDefault:         field.GetIsDefault(),
		EnumOptions:       field.GetEnumOptions(),
		ReferenceEntityId: field.GetReferenceEntityId(),
		SortOrder:         field.GetSortOrder(),
		CreatedAt:         field.GetCreatedAt(),
		UpdatedAt:         field.GetUpdatedAt(),
	}
}

// MapEntitiesWithFields converts entity schema entries, dropping nils.
// Input: downstream entries. Output: mapped entries in order.
func MapEntitiesWithFields(entries []*entityv1.EntityWithFields) []*orchestrav1.EntityWithFields {
	mapped := make([]*orchestrav1.EntityWithFields, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		fields := make([]*orchestrav1.FieldDefinition, 0, len(entry.GetFields()))
		for _, field := range entry.GetFields() {
			if mappedField := MapFieldDefinition(field); mappedField != nil {
				fields = append(fields, mappedField)
			}
		}
		mapped = append(mapped, &orchestrav1.EntityWithFields{
			Entity: MapEntityDefinition(entry.GetEntity()),
			Fields: fields,
		})
	}
	return mapped
}

// fieldTypeLabel renders an entity FieldType enum as the UI label.
// Input: the enum value. Output: label ("text" for unspecified/unknown,
// matching the record service's normalization).
func MapFieldTypeLabel(fieldType entityv1.FieldType) string {
	switch fieldType {
	case entityv1.FieldType_FIELD_TYPE_NUMBER:
		return "number"
	case entityv1.FieldType_FIELD_TYPE_ENUM:
		return "enum"
	case entityv1.FieldType_FIELD_TYPE_BOOLEAN:
		return "boolean"
	case entityv1.FieldType_FIELD_TYPE_DATE:
		return "date"
	case entityv1.FieldType_FIELD_TYPE_DATETIME:
		return "datetime"
	case entityv1.FieldType_FIELD_TYPE_REFERENCE:
		return "reference"
	case entityv1.FieldType_FIELD_TYPE_EMAIL:
		return "email"
	case entityv1.FieldType_FIELD_TYPE_PHONE:
		return "phone"
	case entityv1.FieldType_FIELD_TYPE_URL:
		return "url"
	default:
		return "text"
	}
}

// MapOrganization converts one membership organization to orchestra.v1.
// Input: the downstream organization (may be nil). Output: mapped or nil.
func MapOrganization(org *membershipv1.Organization) *orchestrav1.Organization {
	if org == nil {
		return nil
	}
	return &orchestrav1.Organization{
		OrganizationId: org.GetOrganizationId(),
		Name:           org.GetName(),
		Slug:           org.GetSlug(),
		Status:         org.GetStatus(),
		CreatedAt:      org.GetCreatedAt(),
		UpdatedAt:      org.GetUpdatedAt(),
	}
}

// MapInvitation converts a membership invitation to orchestra.v1.
// Input: the downstream invitation (may be nil). Output: mapped or nil.
func MapInvitation(invitation *membershipv1.Invitation) *orchestrav1.Invitation {
	if invitation == nil {
		return nil
	}
	return &orchestrav1.Invitation{
		InvitationId:      invitation.GetInvitationId(),
		OrganizationId:    invitation.GetOrganizationId(),
		InvitedInternalId: invitation.GetInvitedInternalId(),
		Roles:             MapRoles(invitation.GetRoles()),
		Status:            invitation.GetStatus(),
		InvitedBy:         invitation.GetInvitedBy(),
		ExpiresAt:         invitation.GetExpiresAt(),
		CreatedAt:         invitation.GetCreatedAt(),
		AcceptedAt:        invitation.GetAcceptedAt(),
	}
}

// MapRecord converts a record service record to orchestra.v1.
// Input: the downstream record (may be nil). Output: mapped or nil.
func MapRecord(record *recordv1.Record) *orchestrav1.Record {
	if record == nil {
		return nil
	}
	return &orchestrav1.Record{
		Id:                 record.GetId(),
		OrganizationId:     record.GetOrganizationId(),
		EntityDefinitionId: record.GetEntityDefinitionId(),
		Data:               record.GetData(),
		OwnerId:            record.GetOwnerId(),
		CreatorId:          record.GetCreatorId(),
		CreatedAt:          record.GetCreatedAt(),
		UpdatedAt:          record.GetUpdatedAt(),
	}
}

// MapFilterableField converts a record service filterable field to
// orchestra.v1.
// Input: the downstream field (may be nil). Output: mapped or nil.
func MapFilterableField(field *recordv1.FilterableField) *orchestrav1.FilterableField {
	if field == nil {
		return nil
	}
	return &orchestrav1.FilterableField{
		Name:         field.GetName(),
		DisplayName:  field.GetDisplayName(),
		FieldType:    field.GetFieldType(),
		Operators:    field.GetOperators(),
		EnumOptions:  field.GetEnumOptions(),
		IsSensitive:  field.GetIsSensitive(),
	}
}

// MapProviderAccount converts an identity-link provider account to
// orchestra.v1.
// Input: the downstream provider account (may be nil). Output: mapped or nil.
func MapProviderAccount(account *identityv1.ProviderAccount) *orchestrav1.ProviderAccount {
	if account == nil {
		return nil
	}
	return &orchestrav1.ProviderAccount{
		Id:         account.GetId(),
		Provider:   account.GetProvider(),
		CreatedAt:  account.GetCreatedAt(),
	}
}
