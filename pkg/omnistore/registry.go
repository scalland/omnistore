package omnistore

import (
	"context"
	"fmt"
	"sync"
)

// Driver represents an omnistore driver that can create clients for a specific storage backend.
type Driver interface {
	// Name returns the name/scheme of the driver (e.g., "s3", "gcs", "azure").
	Name() string

	// Open creates a new Client instance using the provided configuration.
	// The cfg parameter contains driver-specific configuration.
	Open(ctx context.Context, cfg any) (Client, error)
}

var (
	// drivers holds the registered drivers, protected by mutex for concurrent access.
	drivers   = make(map[string]Driver)
	driversMu sync.RWMutex
)

// Register registers a driver with the registry.
// It panics if a driver with the same name is already registered.
// This function is typically called in init() functions of driver packages.
func Register(d Driver) {
	driversMu.Lock()
	defer driversMu.Unlock()

	name := d.Name()
	if name == "" {
		panic("omnistore: driver name cannot be empty")
	}

	if _, exists := drivers[name]; exists {
		panic(fmt.Sprintf("omnistore: driver %q is already registered", name))
	}

	drivers[name] = d
}

// Open creates a new Client using the driver registered for the given scheme.
// The scheme parameter identifies which driver to use (e.g., "s3", "gcs").
// The cfg parameter is passed to the driver's Open method.
func Open(ctx context.Context, scheme string, cfg any) (Client, error) {
	driversMu.RLock()
	driver, exists := drivers[scheme]
	driversMu.RUnlock()

	if !exists {
		return nil, &Error{
			Op:  "Open",
			Err: fmt.Errorf("unknown driver scheme %q", scheme),
		}
	}

	client, err := driver.Open(ctx, cfg)
	if err != nil {
		return nil, &Error{
			Op:  "Open",
			Err: fmt.Errorf("failed to open driver %q: %w", scheme, err),
		}
	}

	return client, nil
}

// ListDrivers returns the names of all registered drivers.
// This is useful for debugging and discovery purposes.
func ListDrivers() []string {
	driversMu.RLock()
	defer driversMu.RUnlock()

	names := make([]string, 0, len(drivers))
	for name := range drivers {
		names = append(names, name)
	}
	return names
}
