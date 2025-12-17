package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "modernc.org/sqlite"
)

func openDB() (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:institution.db?cache=shared&mode=rwc")
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}

// Create tables if they don't exist
func initDB(db *sql.DB) error {
	// ---- STUDENTS TABLE ----
	createStudentsTable := `
	CREATE TABLE IF NOT EXISTS students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		admission_no TEXT NOT NULL,
		name TEXT NOT NULL,
		class_name TEXT,
		section TEXT,
		phone_no TEXT,
		parent_name TEXT,
		address TEXT
	);
	`

	if _, err := db.Exec(createStudentsTable); err != nil {
		return fmt.Errorf("create students table: %w", err)
	}

	// ---- CLASSES TABLE ----
	createClassesTable := `
	CREATE TABLE IF NOT EXISTS classes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		section TEXT
	);
	`

	if _, err := db.Exec(createClassesTable); err != nil {
		return fmt.Errorf("create classes table: %w", err)
	}

	// ---- ATTENDANCE TABLE ----
	// For now we just store student_id as sent from client.
	createAttendanceTable := `
	CREATE TABLE IF NOT EXISTS attendance (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		date TEXT NOT NULL,
		status TEXT NOT NULL,
		remarks TEXT
	);
	`

	if _, err := db.Exec(createAttendanceTable); err != nil {
		return fmt.Errorf("create attendance table: %w", err)
	}

	// ---- STAFF TABLE ----
	createStaffTable := `
CREATE TABLE IF NOT EXISTS staff (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    role TEXT,
    phone TEXT,
    email TEXT,
    address TEXT,
    salary REAL,
    join_date TEXT,
    status TEXT
);
`

	if _, err := db.Exec(createStaffTable); err != nil {
		return fmt.Errorf("create staff table: %w", err)
	}

	// ---- FEE_HEADS TABLE ----
	createFeeHeadsTable := `
CREATE TABLE IF NOT EXISTS fee_heads (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);
`
	if _, err := db.Exec(createFeeHeadsTable); err != nil {
		return fmt.Errorf("create fee_heads table: %w", err)
	}

	// ---- FEE_STRUCTURE TABLE ----
	// Each row = amount for one class + one fee head
	createFeeStructureTable := `
CREATE TABLE IF NOT EXISTS fee_structure (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_id INTEGER NOT NULL,
    fee_head_id INTEGER NOT NULL,
    amount REAL NOT NULL
);
`
	if _, err := db.Exec(createFeeStructureTable); err != nil {
		return fmt.Errorf("create fee_structure table: %w", err)
	}

	// ---- FEE_PAYMENTS + ITEMS ----
	createFeePaymentsTable := `
CREATE TABLE IF NOT EXISTS fee_payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id INTEGER NOT NULL,
    date TEXT NOT NULL,
    method TEXT,
    notes TEXT,
    total_amount REAL NOT NULL
);
`
	if _, err := db.Exec(createFeePaymentsTable); err != nil {
		return fmt.Errorf("create fee_payments table: %w", err)
	}

	createFeePaymentItemsTable := `
CREATE TABLE IF NOT EXISTS fee_payment_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    payment_id INTEGER NOT NULL,
    fee_head_id INTEGER NOT NULL,
    amount REAL NOT NULL
);
`
	if _, err := db.Exec(createFeePaymentItemsTable); err != nil {
		return fmt.Errorf("create fee_payment_items table: %w", err)
	}

	log.Println("Database initialized (students, classes, attendance tables ready)")
	return nil
}
