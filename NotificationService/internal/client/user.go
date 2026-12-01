package client

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	user_profile_v1 "github.com/sustatov027-max/ScamBreak/pkg/api/user_profile/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// UserClient интерфейс получения контактных данных пользователя из UserService
type UserClient interface {
	GetUserEmail(ctx context.Context, uid uuid.UUID) (string, error)
	Close() error
}

// UserGRPCClient реализует UserClient поверх gRPC протокола UserProfile
type UserGRPCClient struct {
	conn    *grpc.ClientConn
	client  user_profile_v1.UserProfileClient
	timeout time.Duration
}

// NewUserGRPCClient создаёт gRPC клиент для подключения к UserService
func NewUserGRPCClient(target string, timeout time.Duration) (*UserGRPCClient, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	conn, err := grpc.NewClient(
		target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания gRPC клиента UserService (%s): %w", target, err)
	}

	return &UserGRPCClient{
		conn:    conn,
		client:  user_profile_v1.NewUserProfileClient(conn),
		timeout: timeout,
	}, nil
}

// Close закрывает gRPC соединение с UserService
func (c *UserGRPCClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// GetUserEmail запрашивает email пользователя по его UUID через gRPC метод GetUserContact
func (c *UserGRPCClient) GetUserEmail(ctx context.Context, uid uuid.UUID) (string, error) {
	if uid == uuid.Nil {
		return "", nil
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	reply, err := c.client.GetUserContact(ctxTimeout, &user_profile_v1.GetUserContactRequest{
		UserUid: uid.String(),
	})
	if err != nil {
		st, ok := status.FromError(err)
		if ok && (st.Code() == codes.Unavailable || st.Code() == codes.DeadlineExceeded) {
			return "", fmt.Errorf("UserService временно недоступен: %w", err)
		}
		if errors.Is(ctxTimeout.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("таймаут обращения к UserService: %w", err)
		}
		return "", fmt.Errorf("ошибка вызова GetUserContact: %w", err)
	}

	if !reply.Exists || !reply.IsActive {
		return "", nil
	}

	return reply.Email, nil
}
