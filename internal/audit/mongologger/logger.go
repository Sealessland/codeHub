package mongologger

import (
	"context"
	"time"

	"genie-edgecloud-platform/internal/audit"
	"genie-edgecloud-platform/internal/config"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Logger struct {
	client     *mongo.Client
	collection *mongo.Collection
}

func New(ctx context.Context, cfg config.Config) (*Logger, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return nil, err
	}
	collection := client.Database(cfg.MongoDatabase).Collection(cfg.MongoCollection)
	return &Logger{
		client:     client,
		collection: collection,
	}, nil
}

func (l *Logger) Close(ctx context.Context) error {
	return l.client.Disconnect(ctx)
}

func (l *Logger) Log(ctx context.Context, event audit.Event) error {
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	_, err := l.collection.InsertOne(ctx, event)
	return err
}
