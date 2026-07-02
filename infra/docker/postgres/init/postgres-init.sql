-- ==============================================================================
-- Company Brain PostgreSQL Base Infrastructure Initialization
-- ==============================================================================

-- Enable UUID extension (Required for generating UUID keys across tables)
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Define custom schemas or roles if required for local development.
-- (All actual application tables will be created via migrations in Phase 2.5)
