package repo

import (
	"github.com/google/wire"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/redis/go-redis/v9"
)

// ProviderSet is the Wire provider set for repositories.
var ProviderSet = wire.NewSet(
	ProvideTxManager,
	NewCaseRepo,
	ProvideAdlerCaseRepo,
	ProvideAlertSeenRepo,
	ProvideGraphRepo,
	ProvideRunRepo,
	ProvideEventStore,
)

// ProvideTxManager provides the transaction manager.
func ProvideTxManager(d *data.Data) postgres.TxManager {
	return postgres.NewTxManager(d.DB())
}

// ProvideAdlerCaseRepo provides the adler case repository.
// Returns concrete type so it can implement multiple interfaces.
func ProvideAdlerCaseRepo(d *data.Data, tx postgres.TxManager) *AdlerCaseRepo {
	return NewAdlerCaseRepo(d, tx)
}

// ProvideAlertSeenRepo provides the alert seen repository.
func ProvideAlertSeenRepo(d *data.Data, redis *redis.Client) adler.AlertSeenRepo {
	return NewAlertSeenRepo(d, redis)
}

// ProvideGraphRepo provides the graph repository for observation.
// Returns concrete type so it can implement multiple interfaces.
func ProvideGraphRepo(d *data.Data, tx postgres.TxManager) *GraphRepo {
	return NewGraphRepo(d, tx)
}

// ProvideRunRepo provides the agent run repository.
func ProvideRunRepo(d *data.Data, tx postgres.TxManager) copilot.RunRepo {
	return NewRunRepo(d, tx)
}

// ProvideCopilotCaseRepo provides the case repository for copilot (same as adler).
func ProvideCopilotCaseRepo(repo adler.CaseRepo) copilot.CaseRepo {
	return repo
}

// ProvideCopilotGraphRepo provides the graph repository for copilot (same as observation).
// The copilot.GraphRepo interface is a subset of observation.GraphRepo.
func ProvideCopilotGraphRepo(repo observation.GraphRepo) copilot.GraphRepo {
	return repo
}

// ProvideBusinessCaseRepo provides the business case repository.
func ProvideBusinessCaseRepo(d *data.Data, tx postgres.TxManager) model.BusinessCaseRepo {
	return NewCaseRepo(d, tx)
}

// ProvideEventStore provides the event store.
func ProvideEventStore(d *data.Data, tx postgres.TxManager) casefeed.EventStore {
	return NewEventStore(d, tx)
}
