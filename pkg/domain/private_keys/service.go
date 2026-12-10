package private_keys

import (
	"certwarden-backend/pkg/output"
	"certwarden-backend/pkg/pagination_sort"
	"errors"
	"time"

	"go.uber.org/zap"
)

var errServiceComponent = errors.New("necessary key service component is missing")

// App interface is for connecting to the main app
type App interface {
	GetLogger() *zap.SugaredLogger
	GetOutputter() *output.Service
	GetKeyStorage() Storage
}

// Storage interface for storage functions
type Storage interface {
	GetAllKeys(q pagination_sort.Query) (keys []*Key, totalRows int, err error)
	GetOneKeyById(id int) (*Key, error)
	GetOneKeyByName(name string) (*Key, error)

	PostNewKey(*NewPayload) (*Key, error)

	PutKeyUpdate(*UpdatePayload) (*Key, error)
	PutKeyApiKey(keyId int, apiKey string, updatedAt time.Time) error
	PutKeyApiKeyNew(keyId int, apiKeyNew string, updatedAt time.Time) error

	DeleteKey(int) error

	GetAvailableKeys() ([]*Key, error)
	KeyInUse(id int) (inUse bool, err error)
}

// Service provides the application's private key functionality
type Service struct {
	logger  *zap.SugaredLogger
	output  *output.Service
	storage Storage
}

// NewService creates a new private_key service
func NewService(app App) (*Service, error) {
	service := new(Service)

	// logger
	service.logger = app.GetLogger()
	if service.logger == nil {
		return nil, errServiceComponent
	}

	// output service
	service.output = app.GetOutputter()
	if service.output == nil {
		return nil, errServiceComponent
	}

	// storage
	service.storage = app.GetKeyStorage()
	if service.storage == nil {
		return nil, errServiceComponent
	}

	return service, nil
}
