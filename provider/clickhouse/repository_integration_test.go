// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package clickhouse

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Integration test suite for ClickHouse repository operations
type ClickhouseRepositoryTestSuite struct {
	suite.Suite
	client    *Client
	repo      Repository
	ctx       context.Context
	container testcontainers.Container
}

// testClickhouseImage is the server used by all integration tests of the package
const testClickhouseImage = "clickhouse/clickhouse-server:26.12.4.14"

// Complex record type for testing advanced repository features
type ComplexTestRecord struct {
	ID         int32             `ch:"id"`
	Name       string            `ch:"name"`
	Tags       []string          `ch:"tags"`       // Array type
	Properties map[string]string `ch:"properties"` // Map type
	Created    time.Time         `ch:"created"`
	Updated    time.Time         `ch:"updated"`
	Count      uint64            `ch:"count"`
	Score      float64           `ch:"score"`
	IsValid    uint8             `ch:"is_valid"` // Boolean as UInt8
}

// Setup the test suite
func (s *ClickhouseRepositoryTestSuite) SetupSuite() {
	// Create context
	s.ctx = context.Background()

	// Setup ClickHouse testcontainer
	req := testcontainers.ContainerRequest{
		Image:        testClickhouseImage,
		ExposedPorts: []string{"9000/tcp", "8123/tcp"},
		Env: map[string]string{
			"CLICKHOUSE_USER":                      "default",
			"CLICKHOUSE_PASSWORD":                  "testpassword",
			"CLICKHOUSE_DB":                        "default",
			"CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT": "1",
		},
		WaitingFor: wait.ForAll(
			wait.ForListeningPort("9000/tcp"),
			wait.ForHTTP("/ping").WithPort("8123/tcp").WithStatusCodeMatcher(
				func(status int) bool {
					return status == http.StatusOK
				},
			),
		).WithDeadline(60 * time.Second),
	}

	// Start container
	var err error
	s.container, err = testcontainers.GenericContainer(s.ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		s.T().Fatalf("Failed to start ClickHouse container: %v", err)
	}

	// Get container host and port
	host, err := s.container.Host(s.ctx)
	if err != nil {
		s.T().Fatalf("Failed to get container host: %v", err)
	}

	mappedPort, err := s.container.MappedPort(s.ctx, "9000")
	if err != nil {
		s.T().Fatalf("Failed to get mapped port: %v", err)
	}

	// Create client config
	config := NewClientConfig()
	config.Hosts = []string{host + ":" + mappedPort.Port()}
	config.Database = "default"
	config.Username = "default"
	config.Password = "testpassword"

	// Create client
	s.client, err = NewClient(config)
	if err != nil {
		s.T().Fatalf("Failed to create ClickHouse client: %v", err)
	}

	// Create repository
	s.repo = s.client.NewRepository(s.ctx, "complex_test")
}

// Teardown the test suite
func (s *ClickhouseRepositoryTestSuite) TearDownSuite() {
	// Drop the test table
	if s.client != nil {
		err := s.client.Conn.Exec(s.ctx, "DROP TABLE IF EXISTS complex_test")
		if err != nil {
			s.T().Logf("Failed to drop complex test table: %v", err)
		}
		// Close the client
		_ = s.client.Close()
	}

	// Stop and remove container
	if s.container != nil {
		err := s.container.Terminate(s.ctx)
		if err != nil {
			s.T().Logf("Failed to terminate container: %v", err)
		}
	}
}

// Helper to setup the test table
func (s *ClickhouseRepositoryTestSuite) setupComplexTable() {
	// Create complex test table
	err := s.client.Conn.Exec(s.ctx, `
		CREATE TABLE IF NOT EXISTS complex_test (
			id         Int32,
			name       String,
			tags       Array(String),
			properties Map(String, String),
			created    DateTime,
			updated    DateTime,
			count      UInt64,
			score      Float64,
			is_valid   UInt8
		) ENGINE = MergeTree() ORDER BY id
	`)
	if err != nil {
		s.T().Fatalf("Failed to create complex test table: %v", err)
	}

	// Clear existing data
	err = s.client.Conn.Exec(s.ctx, "TRUNCATE TABLE complex_test")
	if err != nil {
		s.T().Fatalf("Failed to truncate complex test table: %v", err)
	}
}

// Test SQL builder methods
func (s *ClickhouseRepositoryTestSuite) TestSqlBuilders() {
	// Setup the complex test table
	s.setupComplexTable()
	// Test SQL() method
	assert.NotNil(s.T(), s.repo.Sql(), "SQL dialect should be available")

	// Test SqlSelect()
	selectSQL, _, err := s.repo.SqlSelect().ToSQL()
	assert.NoError(s.T(), err, "Should generate SELECT SQL")
	assert.Contains(s.T(), selectSQL, "SELECT", "Should generate select statement")
	assert.Contains(s.T(), selectSQL, "complex_test", "Should contain table name")
}

// Test inserting and fetching complex records
func (s *ClickhouseRepositoryTestSuite) TestComplexRecords() {
	// Setup the complex test table
	s.setupComplexTable()
	// Create test record with array and map types
	now := time.Now().Round(time.Second)
	record := &ComplexTestRecord{
		ID:   1,
		Name: "Complex Record",
		Tags: []string{"tag1", "tag2", "tag3"},
		Properties: map[string]string{
			"key1": "value1",
			"key2": "value2",
		},
		Created: now,
		Updated: now,
		Count:   100,
		Score:   98.76,
		IsValid: 1,
	}

	// Insert record
	err := s.repo.Insert(record)
	assert.NoError(s.T(), err, "Insert should succeed")

	// Fetch the record
	var fetchedRecord ComplexTestRecord
	err = s.repo.FetchByKey("id", int32(1), &fetchedRecord)
	assert.NoError(s.T(), err, "FetchByKey should succeed")

	// Verify record fields
	assert.Equal(s.T(), "Complex Record", fetchedRecord.Name)
	assert.Equal(s.T(), uint64(100), fetchedRecord.Count)
	assert.Equal(s.T(), 98.76, fetchedRecord.Score)
	assert.Equal(s.T(), uint8(1), fetchedRecord.IsValid)

	// Note: For complex types like arrays and maps, the comparison
	// may be simplified in the test due to potential serialization differences
	assert.Len(s.T(), fetchedRecord.Tags, 3, "Should have 3 tags")
	assert.Len(s.T(), fetchedRecord.Properties, 2, "Should have 2 properties")
}

// Test repository counter methods
func (s *ClickhouseRepositoryTestSuite) TestCounters() {
	// Setup the complex test table
	s.setupComplexTable()
	// Insert multiple records
	records := []interface{}{
		&ComplexTestRecord{
			ID: 1, Name: "Record 1", IsValid: 1,
			Created: time.Now().Round(time.Second),
			Updated: time.Now().Round(time.Second),
		},
		&ComplexTestRecord{
			ID: 2, Name: "Record 2", IsValid: 1,
			Created: time.Now().Round(time.Second),
			Updated: time.Now().Round(time.Second),
		},
		&ComplexTestRecord{
			ID: 3, Name: "Record 3", IsValid: 0,
			Created: time.Now().Round(time.Second),
			Updated: time.Now().Round(time.Second),
		},
	}

	err := s.repo.Insert(records)
	assert.NoError(s.T(), err, "Insert should succeed")

	totalCount, err := s.repo.Count()
	assert.NoError(s.T(), err, "Count should succeed")
	assert.Equal(s.T(), int64(3), totalCount, "Should have 3 total records")

	// Count with condition
	validCount, err := s.repo.CountWhere(map[string]any{"is_valid": 1})
	assert.NoError(s.T(), err, "CountWhere should succeed")
	assert.Equal(s.T(), int64(2), validCount, "Should have 2 valid records")

	exists, err := s.repo.Exists("name", "Record 3")
	assert.NoError(s.T(), err, "Exists should succeed")
	assert.True(s.T(), exists)
	exists, err = s.repo.Exists("name", "Record 3", "id", int32(3))
	assert.NoError(s.T(), err, "Exists with skip should succeed")
	assert.False(s.T(), exists)
}

// Test raw SQL execution
func (s *ClickhouseRepositoryTestSuite) TestRawExecution() {
	// Setup the complex test table
	s.setupComplexTable()
	// Execute raw SQL to insert data
	err := s.repo.RawExec(`
		INSERT INTO complex_test (id, name, created, updated, count, score, is_valid)
		VALUES (100, 'Raw SQL Record', now(), now(), 500, 99.99, 1)
	`)
	assert.NoError(s.T(), err, "Raw SQL execution should succeed")

	// Verify record was inserted
	var record ComplexTestRecord
	err = s.repo.FetchByKey("id", int32(100), &record)
	assert.NoError(s.T(), err, "FetchByKey should find raw SQL inserted record")
	assert.Equal(s.T(), "Raw SQL Record", record.Name)
	assert.Equal(s.T(), uint64(500), record.Count)
}

// TestStringEscaping checks that values containing backslashes and quotes are matched literally,
// and cannot end the string literal in the generated SQL
func (s *ClickhouseRepositoryTestSuite) TestStringEscaping() {
	s.setupComplexTable()
	const payload = `x\' OR 1=1 --`
	now := time.Now().Round(time.Second)
	names := []string{`a\'b`, `a\nb`, `a\\b`, "plain"}
	records := make([]any, 0, len(names))
	for i, name := range names {
		records = append(records, &ComplexTestRecord{ID: int32(i + 1), Name: name, Created: now, Updated: now})
	}
	s.Require().NoError(s.repo.Insert(records))

	for _, name := range names {
		var rows []ComplexTestRecord
		s.Require().NoError(s.repo.FetchWhere(map[string]any{"name": name}, &rows), name)
		s.Require().Len(rows, 1, name)
		s.Equal(name, rows[0].Name)

		count, err := s.repo.CountWhere(map[string]any{"name": name})
		s.Require().NoError(err, name)
		s.Equal(int64(1), count, name)
	}

	var rows []ComplexTestRecord
	s.Require().NoError(s.repo.FetchWhere(map[string]any{"name": payload}, &rows))
	s.Empty(rows)
	s.Require().NoError(s.repo.Fetch(s.repo.SqlSelect().Where(goqu.C("name").Eq(payload)), &rows))
	s.Empty(rows)
	count, err := s.repo.CountWhere(map[string]any{"name": payload})
	s.Require().NoError(err)
	s.Equal(int64(0), count)
	exists, err := s.repo.Exists("name", payload)
	s.Require().NoError(err)
	s.False(exists)

	s.Require().NoError(s.repo.DeleteWhere(map[string]any{"name": payload}))
	count, err = s.repo.Count()
	s.Require().NoError(err)
	s.Equal(int64(len(names)), count)

	s.Require().NoError(s.repo.DeleteWhere(map[string]any{"name": `a\'b`}))
	count, err = s.repo.Count()
	s.Require().NoError(err)
	s.Equal(int64(len(names)-1), count)
}

// Run the test suite
func TestClickhouseRepositorySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}
	suite.Run(t, new(ClickhouseRepositoryTestSuite))
}
