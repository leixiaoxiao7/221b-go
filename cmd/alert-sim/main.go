package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Alert struct {
	AlertID      string        `json:"alert_id"`
	TenantID     string        `json:"tenant_id"`
	CaseKey      string        `json:"case_key"`
	AlertType    string        `json:"alert_type"`
	Severity     string        `json:"severity"`
	AccountNo    string        `json:"account_no"`
	SubjectName  string        `json:"subject_name"`
	Counterparty string        `json:"counterparty"`
	AmountMinor  int64         `json:"amount_minor"`
	Currency     string        `json:"currency"`
	AlertTime    time.Time     `json:"alert_time"`
	Transactions []Transaction `json:"transactions"`
}

type Transaction struct {
	TxnID       string    `json:"txn_id"`
	FromAccount string    `json:"from_account"`
	ToAccount   string    `json:"to_account"`
	AmountMinor int64     `json:"amount_minor"`
	Currency    string    `json:"currency"`
	TxnTime     time.Time `json:"txn_time"`
}

func main() {
	var (
		broker   string
		topic    string
		tenant   string
		caseKey  string
		alertID  string
		scenario string
	)

	flag.StringVar(&broker, "broker", "localhost:9092", "Kafka broker address")
	flag.StringVar(&topic, "topic", "alerts.v1", "Kafka topic")
	flag.StringVar(&tenant, "tenant", "bank-hk-01", "Tenant ID")
	flag.StringVar(&caseKey, "case-key", "mule-001", "Case key")
	flag.StringVar(&alertID, "alert-id", "", "Alert ID (auto-generated if empty)")
	flag.StringVar(&scenario, "scenario", "mule", "Scenario: mule, layering, smurfing")
	flag.Parse()

	if alertID == "" {
		alertID = fmt.Sprintf("al-%s-%d", caseKey, time.Now().Unix())
	}

	// Create alert based on scenario
	alert := createAlertForScenario(scenario, alertID, tenant, caseKey)

	// Create Kafka client
	client, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
	)
	if err != nil {
		log.Fatalf("Failed to create Kafka client: %v", err)
	}
	defer client.Close()

	// Serialize alert
	alertJSON, err := json.MarshalIndent(alert, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal alert: %v", err)
	}

	fmt.Println("=== Sending Alert to Kafka ===")
	fmt.Printf("Broker: %s\n", broker)
	fmt.Printf("Topic: %s\n", topic)
	fmt.Printf("Tenant: %s\n", tenant)
	fmt.Printf("Case Key: %s\n", caseKey)
	fmt.Printf("Alert ID: %s\n", alertID)
	fmt.Println()
	fmt.Println("Alert JSON:")
	fmt.Println(string(alertJSON))
	fmt.Println()

	// Send to Kafka
	key := []byte(fmt.Sprintf("%s:%s", tenant, caseKey))
	record := &kgo.Record{
		Topic: topic,
		Key:   key,
		Value: alertJSON,
	}

	ctx := context.Background()
	results := client.ProduceSync(ctx, record)
	if err := results.FirstErr(); err != nil {
		log.Fatalf("Failed to send alert to Kafka: %v", err)
	}

	fmt.Printf("✅ Alert sent successfully to partition %d, offset %d\n",
		results[0].Record.Partition, results[0].Record.Offset)
	fmt.Println()
	fmt.Println("Verify:")
	fmt.Printf("psql -U b221 -d 221b_business -c \"SELECT * FROM cases WHERE case_key='%s';\"\n", caseKey)
}

func createAlertForScenario(scenario, alertID, tenant, caseKey string) *Alert {
	now := time.Now()

	switch scenario {
	case "mule":
		return &Alert{
			AlertID:      alertID,
			TenantID:     tenant,
			CaseKey:      caseKey,
			AlertType:    "mule_account",
			Severity:     "high",
			AccountNo:    "HK-ACC-001234",
			SubjectName:  "John Doe",
			Counterparty: "SG-ACC-567890",
			AmountMinor:  500000, // 5000 HKD
			Currency:     "HKD",
			AlertTime:    now,
			Transactions: []Transaction{
				{
					TxnID:       fmt.Sprintf("txn-%d-001", now.Unix()),
					FromAccount: "HK-ACC-001234",
					ToAccount:   "SG-ACC-567890",
					AmountMinor: 250000,
					Currency:    "HKD",
					TxnTime:     now.Add(-2 * time.Hour),
				},
				{
					TxnID:       fmt.Sprintf("txn-%d-002", now.Unix()),
					FromAccount: "HK-ACC-001234",
					ToAccount:   "US-ACC-999888",
					AmountMinor: 250000,
					Currency:    "HKD",
					TxnTime:     now.Add(-1 * time.Hour),
				},
			},
		}

	case "layering":
		return &Alert{
			AlertID:      alertID,
			TenantID:     tenant,
			CaseKey:      caseKey,
			AlertType:    "layering",
			Severity:     "medium",
			AccountNo:    "HK-ACC-LAYER-001",
			SubjectName:  "Complex Corp",
			Counterparty: "Multiple",
			AmountMinor:  10000000, // 100,000 HKD
			Currency:     "HKD",
			AlertTime:    now,
			Transactions: []Transaction{
				{
					TxnID:       fmt.Sprintf("txn-layer-%d-001", now.Unix()),
					FromAccount: "HK-ACC-LAYER-001",
					ToAccount:   "HK-ACC-LAYER-002",
					AmountMinor: 5000000,
					Currency:    "HKD",
					TxnTime:     now.Add(-5 * time.Hour),
				},
				{
					TxnID:       fmt.Sprintf("txn-layer-%d-002", now.Unix()),
					FromAccount: "HK-ACC-LAYER-002",
					ToAccount:   "HK-ACC-LAYER-003",
					AmountMinor: 5000000,
					Currency:    "HKD",
					TxnTime:     now.Add(-4 * time.Hour),
				},
			},
		}

	case "smurfing":
		txns := make([]Transaction, 10)
		for i := 0; i < 10; i++ {
			txns[i] = Transaction{
				TxnID:       fmt.Sprintf("txn-smurf-%d-%03d", now.Unix(), i),
				FromAccount: fmt.Sprintf("HK-ACC-SMURF-%03d", i),
				ToAccount:   "HK-ACC-TARGET-001",
				AmountMinor: 45000, // 450 HKD (below reporting threshold)
				Currency:    "HKD",
				TxnTime:     now.Add(time.Duration(-i) * time.Minute),
			}
		}

		return &Alert{
			AlertID:      alertID,
			TenantID:     tenant,
			CaseKey:      caseKey,
			AlertType:    "smurfing",
			Severity:     "high",
			AccountNo:    "HK-ACC-TARGET-001",
			SubjectName:  "Target Account",
			Counterparty: "Multiple",
			AmountMinor:  450000, // Total 4500 HKD
			Currency:     "HKD",
			AlertTime:    now,
			Transactions: txns,
		}

	default:
		log.Fatalf("Unknown scenario: %s", scenario)
		return nil
	}
}
