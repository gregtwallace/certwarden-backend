package orders

import (
	"certwarden-backend/pkg/datatypes/job_manager"
	"certwarden-backend/pkg/domain/acme_servers"
	"certwarden-backend/pkg/domain/authorizations"
	"certwarden-backend/pkg/domain/certificates"
	"certwarden-backend/pkg/output"
	"certwarden-backend/pkg/pagination_sort"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/scaleway/scaleway-sdk-go/logger"
	"go.uber.org/zap"
)

var errServiceComponent = errors.New("orders: necessary service component is missing")

// App interface is for connecting to the main app
type App interface {
	GetShutdownContext() context.Context
	GetLogger() *zap.SugaredLogger
	GetOutputter() *output.Service
	GetOrderStorage() Storage
	GetAcmeServerService() *acme_servers.Service
	GetCertificatesService() *certificates.Service

	// for fulfiller
	GetAuthsService() *authorizations.Service
	GetShutdownWaitGroup() *sync.WaitGroup

	IsHttps() bool
	GetHttpClient() *http.Client
	HttpsCertificateName() *string
	LoadHttpsCertificate() error
}

// Storage interface for storage functions
type Storage interface {
	// orders
	GetOneOrder(orderId int) (*Order, error)
	GetOrders(orderIDs []int) ([]*Order, error)
	GetOrdersByCert(certId int, q pagination_sort.Query) (_ []*Order, totalRows int, _ error)
	GetCertNewestValidOrderById(id int) (*Order, error)

	PostNewOrder(payload *NewOrderAcmePayload) (newId int, err error)

	PutOrderACME(payload *UpdateAcmeOrderPayload) error
	PutOrderStatusInvalid(orderId int, updatedAt time.Time) error
	PutOrderRenewalInfo(payload *UpdateRenewalInfoPayload) error
	PutOrderFinalizedKey(orderId, keyId int, updatedAt time.Time) error
	PutOrderPemData(orderId int, CertPayload *CertPayload) error
	PutOrderRevoke(orderId int, updatedAt time.Time) error

	GetAllValidCurrentOrders(q pagination_sort.Query) (_ []*Order, totalRows int, _ error)
	GetAllIncompleteOrderIds() (orderIds []int, err error)
	GetNewestIncompleteCertOrderId(certId int) (orderId int, err error)

	// certs
	PutCertUpdatedAt(certId int, updatedAt time.Time) (err error)
}

// Service provides the application's ACME order functionality
type Service struct {
	shutdownContext   context.Context
	logger            *zap.SugaredLogger
	output            *output.Service
	storage           Storage
	acmeServerService *acme_servers.Service
	authorizations    *authorizations.Service
	certificates      *certificates.Service

	serverCertificateName    *string
	loadHttpsCertificateFunc func() error
	httpClient               *http.Client
	defaultShellPath         string

	postProcessing  *job_manager.Manager[*postProcessJob]
	orderFulfilling *job_manager.Manager[*orderFulfillJob]

	orderPolicy *orderPolicy
}

// NewService creates a new orders service
func NewService(app App, cfg *Config) (*Service, error) {
	service := new(Service)

	// shutdown context
	service.shutdownContext = app.GetShutdownContext()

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
	service.storage = app.GetOrderStorage()
	if service.storage == nil {
		return nil, errServiceComponent
	}

	// acme services
	service.acmeServerService = app.GetAcmeServerService()
	if service.acmeServerService == nil {
		return nil, errServiceComponent
	}

	// auths
	service.authorizations = app.GetAuthsService()
	if service.authorizations == nil {
		return nil, errServiceComponent
	}

	// certificates
	service.certificates = app.GetCertificatesService()
	if service.certificates == nil {
		return nil, errServiceComponent
	}

	// needed to reload App cert on update
	service.serverCertificateName = app.HttpsCertificateName()
	service.loadHttpsCertificateFunc = app.LoadHttpsCertificate

	// order identifier policy (optional)
	var policyCfg *PolicyConfig
	if cfg != nil {
		policyCfg = &cfg.Policy
	}
	var err error
	service.orderPolicy, err = newOrderPolicy(policyCfg)
	if err != nil {
		return nil, err
	}
	if service.orderPolicy != nil {
		service.logger.Infof("orders: identifier policy enabled (%d allowed identifier set(s), %d allowed identifier(s))",
			len(service.orderPolicy.allowedSets), len(service.orderPolicy.allowedIdentifiers))
	}

	// default shell path for post processing
	service.defaultShellPath, err = exec.LookPath("powershell.exe")
	if err != nil {
		service.logger.Debugf("orders: unable to find powershell (%s)", err)
		// then try bash
		service.defaultShellPath, err = exec.LookPath("bash")
		if err != nil {
			service.logger.Debugf("orders: unable to find bash (%s)", err)
			// then try zshell
			service.defaultShellPath, err = exec.LookPath("zsh")
			if err != nil {
				logger.Debugf("orders: unable to find zshell (%s)", err)
				// then try sh
				service.defaultShellPath, err = exec.LookPath("sh")
				if err != nil {
					logger.Debugf("orders: unable to find sh (%s)", err)
					// failed - disable fallback default shell for post processing
					logger.Errorf("orders: unable to find a suitable default shell for certificate post processing scripts")
					service.defaultShellPath = ""
				}
			}
		}
	}

	// httpClient
	service.httpClient = app.GetHttpClient()

	// make post process job manager
	postWorkers := 3
	service.postProcessing = job_manager.NewManager[*postProcessJob](postWorkers, "post processing", app.GetShutdownContext(), app.GetShutdownWaitGroup(), app.GetLogger())
	if service.postProcessing == nil {
		return nil, errServiceComponent
	}

	// make order fulfill job manager
	fulfillingWorkers := 3
	service.orderFulfilling = job_manager.NewManager[*orderFulfillJob](fulfillingWorkers, "order fulfilling", app.GetShutdownContext(), app.GetShutdownWaitGroup(), app.GetLogger())
	if service.orderFulfilling == nil {
		return nil, errServiceComponent
	}

	// start service to automatically place and complete orders
	service.startAutoOrderService(app.GetShutdownContext(), app.GetShutdownWaitGroup())

	return service, nil
}
