package acme_servers

import (
	"context"
	"net/http"
	"sync"

	"go.uber.org/zap"
)

// functions so that acme_servers.Service satisfies the App interface
// contained within acme pkg. This allows acme_servers to start up
// new acme.Service

func (service *Service) GetLogger() *zap.SugaredLogger {
	return service.logger
}

func (service *Service) GetHttpClient() *http.Client {
	return service.httpClient
}

func (service *Service) GetShutdownContext() context.Context {
	return service.shutdownContext
}

func (service *Service) GetShutdownWaitGroup() *sync.WaitGroup {
	return service.shutdownWaitgroup
}
