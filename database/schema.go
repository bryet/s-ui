package database

import "github.com/alireza0/s-ui/database/model"

// table pairs a database table with its model. The list used to be
// written out twice, in InitDB and in GetDb, and drifted: Service and Tokens
// were migrated but never backed up.
type table struct {
	// name is what the backup endpoint's exclude parameter matches on.
	name  string
	model any
}

// schema is the whole database: adding a model here migrates it and backs it up.
func schema() []table {
	return []table{
		{"settings", &model.Setting{}},
		{"tls", &model.Tls{}},
		{"inbounds", &model.Inbound{}},
		{"outbounds", &model.Outbound{}},
		{"services", &model.Service{}},
		{"endpoints", &model.Endpoint{}},
		{"users", &model.User{}},
		{"tokens", &model.Tokens{}},
		{"stats", &model.Stats{}},
		{"clients", &model.Client{}},
		{"changes", &model.Changes{}},
	}
}

// schemaModels returns the models in schema order, for AutoMigrate.
func schemaModels() []any {
	tables := schema()
	models := make([]any, 0, len(tables))
	for _, t := range tables {
		models = append(models, t.model)
	}
	return models
}
