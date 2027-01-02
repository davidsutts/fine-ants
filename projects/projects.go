package projects

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ausocean/cloud/datastore"
	"github.com/google/uuid"
)

const TypeProject = "Project"

// Project represents a group of related transactions, such as a big purchase,
// a sale, or an ongoing expense like electricity bills.
type Project struct {
	ID          string
	Name        string
	Description string
	Category    string // Optional default category for transactions in this project
	CreatedAt   time.Time
}

func (p *Project) Copy(datastore.Entity) (datastore.Entity, error) {
	return nil, datastore.ErrUnimplemented
}

func (p *Project) GetCache() datastore.Cache { return nil }

// CreateProject creates a new project.
func CreateProject(ctx context.Context, store datastore.Store, name, description, category string) (Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, fmt.Errorf("project name is required")
	}
	p := Project{
		ID:          uuid.NewString(),
		Name:        name,
		Description: strings.TrimSpace(description),
		Category:    strings.TrimSpace(category),
		CreatedAt:   time.Now(),
	}
	if err := store.Create(ctx, store.NameKey(TypeProject, p.ID), &p); err != nil {
		return Project{}, err
	}
	return p, nil
}

// UpdateProject updates an existing project.
func UpdateProject(ctx context.Context, store datastore.Store, id, name, description, category string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("project name is required")
	}
	dst := &Project{}
	return store.Update(ctx, store.NameKey(TypeProject, id), func(e datastore.Entity) {
		p, ok := e.(*Project)
		if !ok {
			return
		}
		p.Name = name
		p.Description = strings.TrimSpace(description)
		p.Category = strings.TrimSpace(category)
	}, dst)
}

// DeleteProject deletes a project. Transaction unassignment should be handled
// by the caller to avoid a circular dependency with the transactions package.
func DeleteProject(ctx context.Context, store datastore.Store, id string) error {
	return store.Delete(ctx, store.NameKey(TypeProject, id))
}

// GetAllProjects retrieves all projects, sorted by name.
func GetAllProjects(ctx context.Context, store datastore.Store) ([]Project, error) {
	out := []Project{}
	q := store.NewQuery(TypeProject, false, "ID")
	_, err := store.GetAll(ctx, q, &out)
	if err != nil {
		return nil, fmt.Errorf("unable to get all projects: %w", err)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// GetProject retrieves a single project by ID.
func GetProject(ctx context.Context, store datastore.Store, id string) (Project, error) {
	p := Project{}
	key := store.NameKey(TypeProject, id)
	err := store.Get(ctx, key, &p)
	if err != nil {
		return Project{}, fmt.Errorf("unable to get project %s: %w", id, err)
	}
	return p, nil
}
