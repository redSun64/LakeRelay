package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr                  string
	DataDir               string
	DBPath                string
	DBDriver              string
	DBDSN                 string
	DuckLakeCatalogDriver string
	DuckLakeCatalogDSN    string
	StorageMode           string
	S3Endpoint            string
	S3Bucket              string
	S3Prefix              string
	S3Region              string
	S3PathStyle           bool
	S3AccessKey           string
	S3SecretKey           string
	DuckDBPath            string
	WebDir                string
	AdminToken            string
	MaxUploadMB           int64
	MaxConcurrentRuns     int
	RunLogRetention       int
	DagsterGraphQLURL     string
	DagsterLocationName   string
	DagsterInternalToken  string
	EnableTestFaults      bool
	CDCEngine             string
	CDCSyncInterval       time.Duration
	OLakeBinDir           string
	OLakePostgresBin      string
	OLakeMySQLBin         string
	OLakeBins             map[string]string
	Version               string
	BuildCommit           string
}

func Load() Config {
	dataDir := env("ADS_DATA_DIR", "./data")
	abs, err := filepath.Abs(dataDir)
	if err == nil {
		dataDir = abs
	}
	maxMB, _ := strconv.ParseInt(env("ADS_MAX_UPLOAD_MB", "20"), 10, 64)
	if maxMB <= 0 {
		maxMB = 20
	}
	maxRuns, _ := strconv.Atoi(env("ADS_MAX_CONCURRENT_RUNS", "2"))
	if maxRuns <= 0 {
		maxRuns = 2
	}
	retention, _ := strconv.Atoi(env("ADS_RUN_HISTORY_LIMIT", "500"))
	if retention <= 0 {
		retention = 500
	}
	cdcInterval := 5 * time.Minute
	if raw := env("ADS_CDC_SYNC_INTERVAL", ""); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= 5*time.Second {
			cdcInterval = d
		}
	}
	cdcEngine := strings.ToLower(env("ADS_CDC_ENGINE", "auto"))
	switch cdcEngine {
	case "auto", "olake", "native":
	default:
		cdcEngine = "auto"
	}
	olakeBins := map[string]string{}
	for fam, key := range map[string]string{
		"postgresql": "ADS_OLAKE_POSTGRES_BIN",
		"mysql":      "ADS_OLAKE_MYSQL_BIN",
		"sqlserver":  "ADS_OLAKE_MSSQL_BIN",
		"mongodb":    "ADS_OLAKE_MONGODB_BIN",
		"oracle":     "ADS_OLAKE_ORACLE_BIN",
		"kafka":      "ADS_OLAKE_KAFKA_BIN",
		"s3":         "ADS_OLAKE_S3_BIN",
		"db2":        "ADS_OLAKE_DB2_BIN",
	} {
		if v := env(key, ""); v != "" {
			olakeBins[fam] = v
		}
	}
	dbDriver := strings.ToLower(env("ADS_DB_DRIVER", "sqlite"))
	if dbDriver != "postgres" {
		dbDriver = "sqlite"
	}
	dbDSN := env("ADS_DB_DSN", "")
	dlDriver := strings.ToLower(env("ADS_DUCKLAKE_CATALOG_DRIVER", "sqlite"))
	if dlDriver != "postgres" {
		dlDriver = "sqlite"
	}
	dlDSN := env("ADS_DUCKLAKE_CATALOG_DSN", "")
	if dlDriver == "postgres" && dlDSN == "" {
		dlDSN = dbDSN
	}
	storageMode := strings.ToLower(env("ADS_STORAGE_MODE", "local"))
	if storageMode != "s3" {
		storageMode = "local"
	}
	s3Endpoint := env("ADS_S3_ENDPOINT", "")
	s3PathStyleRaw := strings.ToLower(env("ADS_S3_PATH_STYLE", ""))
	s3PathStyle := s3Endpoint != ""
	if s3PathStyleRaw == "false" || s3PathStyleRaw == "0" {
		s3PathStyle = false
	} else if s3PathStyleRaw == "true" || s3PathStyleRaw == "1" {
		s3PathStyle = true
	}
	s3Access := env("ADS_S3_ACCESS_KEY", env("AWS_ACCESS_KEY_ID", ""))
	s3Secret := env("ADS_S3_SECRET_KEY", env("AWS_SECRET_ACCESS_KEY", ""))
	return Config{
		Addr:                  env("ADS_ADDR", ":8080"),
		DataDir:               dataDir,
		DBPath:                env("ADS_DB_PATH", filepath.Join(dataDir, "ads.db")),
		DBDriver:              dbDriver,
		DBDSN:                 dbDSN,
		DuckLakeCatalogDriver: dlDriver,
		DuckLakeCatalogDSN:    dlDSN,
		StorageMode:           storageMode,
		S3Endpoint:            s3Endpoint,
		S3Bucket:              env("ADS_S3_BUCKET", ""),
		S3Prefix:              strings.Trim(env("ADS_S3_PREFIX", ""), "/"),
		S3Region:              env("ADS_S3_REGION", "us-east-1"),
		S3PathStyle:           s3PathStyle,
		S3AccessKey:           s3Access,
		S3SecretKey:           s3Secret,
		DuckDBPath:            env("ADS_DUCKDB_PATH", filepath.Join(dataDir, "warehouse.duckdb")),
		WebDir:                env("ADS_WEB_DIR", ""),
		AdminToken:            os.Getenv("ADS_ADMIN_TOKEN"),
		MaxUploadMB:           maxMB,
		MaxConcurrentRuns:     maxRuns,
		RunLogRetention:       retention,
		DagsterGraphQLURL:     env("ADS_DAGSTER_GRAPHQL_URL", ""),
		DagsterLocationName:   env("ADS_DAGSTER_LOCATION_NAME", "ads_orchestrator"),
		DagsterInternalToken:  os.Getenv("ADS_DAGSTER_INTERNAL_TOKEN"),
		EnableTestFaults:      os.Getenv("ADS_ENABLE_TEST_FAULTS") == "1",
		CDCEngine:             cdcEngine,
		CDCSyncInterval:       cdcInterval,
		OLakeBinDir:           env("ADS_OLAKE_BIN_DIR", ""),
		OLakePostgresBin:      env("ADS_OLAKE_POSTGRES_BIN", ""),
		OLakeMySQLBin:         env("ADS_OLAKE_MYSQL_BIN", ""),
		OLakeBins:             olakeBins,
		Version:               env("ADS_VERSION", "0.1.0"),
		BuildCommit:           env("ADS_BUILD_COMMIT", "dev"),
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
