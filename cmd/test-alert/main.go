package main

import (
	"context"
	"fmt"
	"log"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func main() {
	// Create a test alert using the proto model
	alert := &v1.Alert{
		AlertId:  fmt.Sprintf("test-alert-%d", time.Now().Unix()),
		TenantId: "bank-hk-01",
		Source:   "core",
		CaseKey:  "test-case-001",
		OccurredAt: timestamppb.Now(),
		Subjects: []*v1.Subject{
			{
				Names: []*v1.Name{
					{Text: "John Doe", Lang: "en"},
				},
				IdNoHash: "hash-12345",
				Accounts: []string{"HK-ACC-001234"},
			},
		},
		Txns: []*v1.Txn{
			{
				TxnId:       fmt.Sprintf("txn-%d", time.Now().Unix()),
				FromAccount: "HK-ACC-001234",
				ToAccount:   "SG-ACC-567890",
				AmountMinor: 500000,
				Currency:    "HKD",
				BookedAt:    timestamppb.Now(),
			},
		},
	}

	// Marshal to protobuf JSON
	alertJSON, err := protojson.Marshal(alert)
	if err != nil {
		log.Fatalf("Failed to marshal alert: %v", err)
	}

	fmt.Println("=== Sending Alert to Kafka ===")
	fmt.Printf("Alert ID: %s\n", alert.AlertId)
	fmt.Printf("Tenant: %s\n", alert.TenantId)
	fmt.Printf("Case Key: %s\n", alert.CaseKey)
	fmt.Println("\nAlert protobuf JSON:")
	fmt.Println(string(alertJSON))
	fmt.Println()

	// Create Kafka client
	client, err := kgo.NewClient(
		kgo.SeedBrokers("localhost:9092"),
	)
	if err != nil {
		log.Fatalf("Failed to create Kafka client: %v", err)
	}
	defer client.Close()

	// Send to Kafka
	key := []byte(fmt.Sprintf("%s:%s", alert.TenantId, alert.CaseKey))
	record := &kgo.Record{
		Topic: "alerts.v1",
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
	fmt.Println("Verify in database:")
	fmt.Printf("psql -U b221 -d 221b -c \"SELECT * FROM cases WHERE case_key='%s';\"\n", alert.CaseKey)
}
