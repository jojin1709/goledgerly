package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"goledgerly/internal/middleware"
	"goledgerly/internal/models"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// ErrInvalidCredentials is returned for any failed login without disclosing
// whether the username exists.
var ErrInvalidCredentials = errors.New("invalid username or password")

const (
	argonTime    uint32 = 1
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 4
	argonKeyLen  uint32 = 32
	argonSaltLen        = 16
)

// HashPassword hashes a plaintext password using Argon2id with a random salt.
func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must be at least 8 characters")
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword compares a plaintext password against a stored Argon2id hash.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, t uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &t, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	actualHash := argon2.IDKey([]byte(password), salt, t, memory, threads, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(actualHash, expectedHash) == 1
}

// GenerateRandomSecret returns a cryptographically random URL-safe secret.
func GenerateRandomSecret(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// LoginResult is returned on successful authentication.
type LoginResult struct {
	Token     string          `json:"token"`
	ExpiresAt int64           `json:"expires_at"`
	User      models.User     `json:"user"`
}

// Service manages user authentication and initial admin provisioning.
type Service struct {
	conn        *sql.DB
	tokenSecret string
	tokenTTL    time.Duration
}

// NewService creates an auth Service.
func NewService(conn *sql.DB, tokenSecret string, tokenTTL time.Duration) *Service {
	if tokenTTL <= 0 {
		tokenTTL = 12 * time.Hour
	}
	return &Service{
		conn:        conn,
		tokenSecret: tokenSecret,
		tokenTTL:    tokenTTL,
	}
}

// EnsureInitialAdmin seeds an administrator account if no users exist for
// companyID. If initialPassword is empty, a random password is generated and
// returned once for initial setup; otherwise an empty string is returned.
func (s *Service) EnsureInitialAdmin(ctx context.Context, companyID int64, initialPassword string) (generatedPassword string, created bool, err error) {
	var count int
	if err := s.conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE company_id = ?`, companyID).Scan(&count); err != nil {
		return "", false, fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return "", false, nil
	}

	pw := strings.TrimSpace(initialPassword)
	if pw == "" {
		pw, err = GenerateRandomSecret(15)
		if err != nil {
			return "", false, fmt.Errorf("generate initial admin password: %w", err)
		}
		generatedPassword = pw
	}

	hash, err := HashPassword(pw)
	if err != nil {
		return "", false, err
	}

	if _, err := s.conn.ExecContext(ctx, `
		INSERT INTO users (company_id, username, full_name, password_hash, role, is_active)
		VALUES (?, 'admin', 'Administrator', ?, 'admin', 1)`,
		companyID, hash,
	); err != nil {
		return "", false, fmt.Errorf("seed initial admin: %w", err)
	}
	return generatedPassword, true, nil
}

// CreateUser creates a new user with an Argon2id hashed password.
func (s *Service) CreateUser(ctx context.Context, companyID int64, username, fullName, password string, role models.UserRole) (models.User, error) {
	uname := strings.TrimSpace(strings.ToLower(username))
	fname := strings.TrimSpace(fullName)
	if uname == "" || fname == "" {
		return models.User{}, errors.New("username and full_name are required")
	}
	switch role {
	case models.RoleAdmin, models.RoleManager, models.RoleCashier, models.RoleAuditor:
	default:
		return models.User{}, fmt.Errorf("invalid role %q", role)
	}
	hash, err := HashPassword(password)
	if err != nil {
		return models.User{}, err
	}

	res, err := s.conn.ExecContext(ctx, `
		INSERT INTO users (company_id, username, full_name, password_hash, role, is_active)
		VALUES (?, ?, ?, ?, ?, 1)`,
		companyID, uname, fname, hash, string(role),
	)
	if err != nil {
		return models.User{}, fmt.Errorf("insert user: %w", err)
	}
	id, _ := res.LastInsertId()
	return models.User{
		ID:        id,
		CompanyID: companyID,
		Username:  uname,
		FullName:  fname,
		Role:      role,
		IsActive:  true,
	}, nil
}

// Login authenticates a user and returns a signed bearer token compatible with
// middleware.Auth.
func (s *Service) Login(ctx context.Context, companyID int64, username, password string) (LoginResult, error) {
	uname := strings.TrimSpace(strings.ToLower(username))
	if uname == "" || password == "" {
		return LoginResult{}, ErrInvalidCredentials
	}

	var u models.User
	var roleStr string
	var activeInt int
	var createdStr, updatedStr string

	err := s.conn.QueryRowContext(ctx, `
		SELECT id, company_id, username, full_name, password_hash, role, is_active, created_at, updated_at
		FROM users WHERE company_id = ? AND lower(username) = ?`,
		companyID, uname,
	).Scan(&u.ID, &u.CompanyID, &u.Username, &u.FullName, &u.PasswordHash, &roleStr, &activeInt, &createdStr, &updatedStr)
	if err != nil {
		// Perform dummy verification work to reduce timing side-channel differences.
		_ = VerifyPassword(password, "$argon2id$v=19$m=65536,t=1,p=4$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
		return LoginResult{}, ErrInvalidCredentials
	}

	u.Role = models.UserRole(roleStr)
	u.IsActive = activeInt == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	u.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)

	if !u.IsActive || !VerifyPassword(password, u.PasswordHash) {
		return LoginResult{}, ErrInvalidCredentials
	}

	exp := time.Now().UTC().Add(s.tokenTTL).Unix()
	tok, err := middleware.SignToken(s.tokenSecret, middleware.Claims{
		UserID:    u.ID,
		CompanyID: u.CompanyID,
		Username:  u.Username,
		Role:      u.Role,
		ExpiresAt: exp,
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("sign session token: %w", err)
	}

	return LoginResult{
		Token:     tok,
		ExpiresAt: exp,
		User:      u,
	}, nil
}
