package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
)

// scenarioFile mirrors testdata/scenario_mule.json. Seed alerts stay local;
// only the alerts array is produced (the demo case already exists).
type scenarioFile struct {
	Seed   []json.RawMessage `json:"seed_alerts"`
	Alerts []json.RawMessage `json:"alerts"`
}

// run produces every alert in the scenario file to the topic, keyed by
// tenant_id:case_key so the consumer partitions per case. Values are the
// protojson encoding of v1.Alert.
func run(brokers, topic, scenarioPath string) error {
	data, err := os.ReadFile(scenarioPath)
	if err != nil {
		return fmt.Errorf("read scenario: %w", err)
	}
	var sc scenarioFile
	if err := json.Unmarshal(data, &sc); err != nil {
		return fmt.Errorf("parse scenario: %w", err)
	}
	if len(sc.Alerts) == 0 {
		return fmt.Errorf("scenario %s has no alerts", scenarioPath)
	}

	client, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		return fmt.Errorf("kafka client: %w", err)
	}
	defer client.Close()

	ctx := context.Background()
	unmarshal := protojson.UnmarshalOptions{DiscardUnknown: true}
	for i, raw := range sc.Alerts {
		var alert v1.Alert
		if err := unmarshal.Unmarshal(raw, &alert); err != nil {
			return fmt.Errorf("alert %d: protojson: %w", i, err)
		}
		// Produce canonical protojson (scenario files may carry _comment keys).
		value, err := protojson.Marshal(&alert)
		if err != nil {
			return fmt.Errorf("alert %d: marshal: %w", i, err)
		}
		key := []byte(alert.GetTenantId() + ":" + alert.GetCaseKey())
		rec := &kgo.Record{Topic: topic, Key: key, Value: value}
		if err := client.ProduceSync(ctx, rec).FirstErr(); err != nil {
			return fmt.Errorf("produce alert %s: %w", alert.GetAlertId(), err)
		}
		fmt.Printf("sent %s key=%s\n", alert.GetAlertId(), key)
	}
	return nil
}

func main() {
	var (
		broker   string
		topic    string
		scenario string
	)

	flag.StringVar(&broker, "broker", "localhost:9092", "Kafka broker address")
	flag.StringVar(&topic, "topic", "alerts.v1", "Kafka topic")
	flag.StringVar(&scenario, "scenario", "testdata/scenario_mule.json", "Scenario JSON file (seed_alerts stay local)")
	flag.Parse()

	if err := run(broker, topic, scenario); err != nil {
		log.Fatalf("alert-sim: %v", err)
	}
	fmt.Println("all alerts sent")
}
