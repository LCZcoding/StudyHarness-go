package dbschema

import _ "embed"

//go:embed schema.sql
var Schema string

//go:embed migration-v3.sql
var MigrationV3 string

//go:embed migration-v4.sql
var MigrationV4 string

//go:embed site-analytics.sql
var SiteAnalytics string
