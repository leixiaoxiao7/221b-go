package service

import (
	"github.com/google/wire"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/data"
)

// ProviderSet is the Wire provider set for the service layer.
var ProviderSet = wire.NewSet(
	ProvideInvestigationService,
	ProvideAuditVerifier,
)

// ProvideInvestigationService provides the investigation service.
func ProvideInvestigationService(
	adlerUC *adler.Usecase,
	obsUC *observation.Usecase,
	radixUC *radix.Usecase,
	verifier *casefeed.AuditVerifier,
	d *data.Data,
	cases model.BusinessCaseRepo,
	events casefeed.EventStore,
) *InvestigationService {
	return NewInvestigationService(adlerUC, obsUC, radixUC, verifier).
		WithData(d).
		WithCases(cases).
		WithEvents(events)
}

// ProvideAuditVerifier provides the audit verifier.
func ProvideAuditVerifier(events casefeed.EventStore) *casefeed.AuditVerifier {
	return casefeed.NewAuditVerifier(events)
}
