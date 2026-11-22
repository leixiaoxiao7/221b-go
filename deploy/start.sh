#!/bin/bash
set -e

echo "=== 221b-Go Database Infrastructure Setup ==="
echo ""

# Change to deploy directory
cd "$(dirname "$0")"

# Check if docker-compose is available
if ! command -v docker-compose &> /dev/null; then
    echo "Error: docker-compose is not installed"
    exit 1
fi

# Start services
echo "Starting services..."
docker-compose up -d

# Wait for PostgreSQL to be ready
echo ""
echo "Waiting for PostgreSQL to be ready..."
until docker exec 221b-business-postgres pg_isready -U b221 -d 221b_business > /dev/null 2>&1; do
    printf '.'
    sleep 1
done
echo " Ready!"

# Wait for Redis
echo "Waiting for Redis to be ready..."
until docker exec 221b-redis redis-cli ping > /dev/null 2>&1; do
    printf '.'
    sleep 1
done
echo " Ready!"

# Wait for RedPanda
echo "Waiting for RedPanda to be ready..."
until docker exec 221b-redpanda rpk cluster info > /dev/null 2>&1; do
    printf '.'
    sleep 1
done
echo " Ready!"

# Wait for RabbitMQ
echo "Waiting for RabbitMQ to be ready..."
until docker exec 221b-rabbitmq rabbitmq-diagnostics ping > /dev/null 2>&1; do
    printf '.'
    sleep 1
done
echo " Ready!"

echo ""
echo "=== All Services Started Successfully ==="
echo ""
echo "Services:"
echo "  - PostgreSQL: localhost:5432 (user: b221, db: 221b_business)"
echo "  - Redis: localhost:6379"
echo "  - RedPanda (Kafka): localhost:9092"
echo "  - RabbitMQ: localhost:5672 (Management UI: http://localhost:15672)"
echo ""
echo "Check status:"
echo "  docker-compose ps"
echo ""
echo "View logs:"
echo "  docker-compose logs -f [service_name]"
echo ""
echo "Stop services:"
echo "  docker-compose down"
echo ""
echo "Clean up (WARNING: deletes all data):"
echo "  docker-compose down -v"
echo ""
