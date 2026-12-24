package clients

import (
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// Clients bundles the warm downstream gRPC clients Orchestra depends on.
// Channels are long-lived for the process lifetime (see Close).
type Clients struct {
	User       userv1.UserServiceClient
	Membership membershipv1.MembershipServiceClient
	Entity     entityv1.EntityServiceClient
	Identity   identityv1.IdentityServiceClient
	Record     recordv1.RecordServiceClient

	conns []*grpc.ClientConn
}

// Dial creates warm gRPC connections to the user, membership, entity,
// identity-link, and record services. One connection per service is kept for the process lifetime
// so call latency excludes connection setup.
// Inputs: user, membership, entity, identity-link, and record addresses (host:port). Output: the
// Clients bundle, or an error if a connection cannot be created (Dial is
// lazy: a down downstream surfaces per-call, not at startup).
func Dial(userAddr, membershipAddr, entityAddr, identityAddr, recordAddr string) (*Clients, error) {
	userConn, err := grpc.NewClient(userAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial user service at %s: %w", userAddr, err)
	}
	membershipConn, err := grpc.NewClient(membershipAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		_ = userConn.Close()
		return nil, fmt.Errorf("dial membership service at %s: %w", membershipAddr, err)
	}
	entityConn, err := grpc.NewClient(entityAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		_ = userConn.Close()
		_ = membershipConn.Close()
		return nil, fmt.Errorf("dial entity service at %s: %w", entityAddr, err)
	}
	identityConn, err := grpc.NewClient(identityAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		_ = userConn.Close()
		_ = membershipConn.Close()
		_ = entityConn.Close()
		return nil, fmt.Errorf("dial identity-link service at %s: %w", identityAddr, err)
	}
	recordConn, err := grpc.NewClient(recordAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		_ = userConn.Close()
		_ = membershipConn.Close()
		_ = entityConn.Close()
		_ = identityConn.Close()
		return nil, fmt.Errorf("dial record service at %s: %w", recordAddr, err)
	}
	return &Clients{
		User:       userv1.NewUserServiceClient(userConn),
		Membership: membershipv1.NewMembershipServiceClient(membershipConn),
		Entity:     entityv1.NewEntityServiceClient(entityConn),
		Identity:   identityv1.NewIdentityServiceClient(identityConn),
		Record:     recordv1.NewRecordServiceClient(recordConn),
		conns:      []*grpc.ClientConn{userConn, membershipConn, entityConn, identityConn, recordConn},
	}, nil
}

// Close closes every downstream connection created by Dial.
// Input: none. Output: none; close errors are ignored (process shutdown).
func (c *Clients) Close() {
	for _, conn := range c.conns {
		_ = conn.Close()
	}
}
