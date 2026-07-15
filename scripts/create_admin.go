// Command create_admin is a one-time setup utility for creating the initial
// super admin account. It connects to MongoDB using the same configuration
// as the main server and prompts for username, email, and password.
//
// Usage:
//
//	go run scripts/create_admin.go
//
// The .env file in the project root is loaded automatically if present.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"sage/internal/auth"
	"sage/internal/config"
	"sage/internal/database"
	"sage/internal/models"
)

func main() {
	if err := godotenv.Load(); err != nil {
		fmt.Println("Warning: no .env file found")
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := database.NewClient(ctx, cfg.MongoURI)
	if err != nil {
		fmt.Printf("Failed to connect to MongoDB: %v\n", err)
		os.Exit(1)
	}
	defer db.Disconnect(ctx)

	repo := auth.NewRepository(db, cfg.MongoDB)
	if err := repo.EnsureIndexes(ctx); err != nil {
		fmt.Printf("Warning: failed to create indexes: %v\n", err)
	}

	reader := bufio.NewReader(os.Stdin)

	fmt.Println("=== Create Super Admin ===")
	fmt.Println("This user will have full access to all organizations and teams.")
	fmt.Println()

	fmt.Print("Enter username: ")
	username, _ := reader.ReadString('\n')
	username = strings.TrimSpace(username)

	fmt.Print("Enter email: ")
	email, _ := reader.ReadString('\n')
	email = strings.TrimSpace(email)

	fmt.Print("Enter password: ")
	password, _ := reader.ReadString('\n')
	password = strings.TrimSpace(password)

	if username == "" || email == "" || password == "" {
		fmt.Println("Username, email, and password cannot be empty")
		os.Exit(1)
	}

	if len(password) < 8 {
		fmt.Println("Password must be at least 8 characters")
		os.Exit(1)
	}

	user, err := repo.CreateUser(ctx, primitive.NilObjectID, username, email, password, true)
	if err != nil {
		fmt.Printf("Failed to create super admin: %v\n", err)
		os.Exit(1)
	}

	orgRepo := database.NewOrgRepository(db, cfg.MongoDB)
	if err := orgRepo.EnsureIndexes(ctx); err != nil {
		fmt.Printf("Warning: failed to create org indexes: %v\n", err)
	}

	fmt.Printf("\n✅ Super admin created successfully!\n")
	fmt.Printf("   Username:    %s\n", user.Username)
	fmt.Printf("   Email:       %s\n", user.Email)
	fmt.Printf("   ID:          %s\n", user.ID.Hex())
	fmt.Printf("   Super Admin: %v\n", user.IsSuperAdmin)
	fmt.Printf("\nRole: %s\n", models.RoleSuperAdmin)
	fmt.Printf("\nYou can now login via POST /auth/login\n")
}