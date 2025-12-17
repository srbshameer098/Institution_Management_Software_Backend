package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jung-kurt/gofpdf"
)

// ------------ MODELS ------------

type Student struct {
	ID          int    `json:"id"`
	AdmissionNo string `json:"admission_no"`
	Name        string `json:"name"`
	ClassName   string `json:"class_name"`
	Section     string `json:"section"`
	Phone       string `json:"phone_no"`
	ParentName  string `json:"parent_name"`
	Address     string `json:"address"`
}

type Class struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Section string `json:"section"`
}

type Attendance struct {
	ID        int    `json:"id"`
	StudentID int    `json:"student_id"`
	Date      string `json:"date"`   // ISO string from Flutter
	Status    string `json:"status"` // e.g. "P" or "A"
	Remarks   string `json:"remarks"`
}

type Staff struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Role     string  `json:"role"`
	Phone    string  `json:"phone"`
	Email    string  `json:"email"`
	Address  string  `json:"address"`
	Salary   float64 `json:"salary"`
	JoinDate string  `json:"join_date"` // ISO string from Flutter
	Status   string  `json:"status"`
}

type FeeHead struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type FeeStructureItem struct {
	ID        int     `json:"id"`
	ClassID   int     `json:"class_id"`
	FeeHeadID int     `json:"fee_head_id"`
	Amount    float64 `json:"amount"`
}

type FeePayment struct {
	ID        int              `json:"id"`
	StudentID int              `json:"student_id"`
	Date      string           `json:"date"` // ISO string
	Method    string           `json:"method"`
	Notes     string           `json:"notes"`
	Total     float64          `json:"total_amount"`
	Items     []FeePaymentItem `json:"items"`
}

type FeeHeadSummary struct {
	FeeHeadID   int     `json:"fee_head_id"`
	FeeHeadName string  `json:"fee_head_name"`
	TotalAmount float64 `json:"total_amount"`
}

type StudentFeeSummary struct {
	StudentID       int              `json:"student_id"`
	TotalPaid       float64          `json:"total_paid"`
	PaymentsCount   int              `json:"payments_count"`
	LastPaymentDate string           `json:"last_payment_date"`
	ByHead          []FeeHeadSummary `json:"by_head"`
}

type FeePaymentItem struct {
	ID        int     `json:"id"`
	PaymentID int     `json:"payment_id"`
	FeeHeadID int     `json:"fee_head_id"`
	Amount    float64 `json:"amount"`
	// Optional extra field for API:
	FeeHeadName string `json:"fee_head_name"`
}
type FeePaymentReportRow struct {
	ID          int     `json:"id"`
	StudentID   int     `json:"student_id"`
	StudentName string  `json:"student_name"`
	Date        string  `json:"date"`
	Method      string  `json:"method"`
	TotalAmount float64 `json:"total_amount"`
}

type FeeReport struct {
	From        string                `json:"from"`
	To          string                `json:"to"`
	TotalAmount float64               `json:"total_amount"`
	Count       int                   `json:"count"`
	Payments    []FeePaymentReportRow `json:"payments"`
}

type AttendanceReportRow struct {
	Date         string `json:"date"`
	ClassName    string `json:"class_name"`
	Section      string `json:"section"`
	PresentCount int    `json:"present_count"`
	AbsentCount  int    `json:"absent_count"`
}

type AttendanceReport struct {
	From   string                `json:"from"`
	To     string                `json:"to"`
	Rows   []AttendanceReportRow `json:"rows"`
	TotalP int                   `json:"total_present"`
	TotalA int                   `json:"total_absent"`
}

// ------------ APP STRUCT ------------

type App struct {
	db *sql.DB
}

// ------------ HANDLERS ------------

// GET /health
func (a *App) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

// /students → GET (list) and POST (create)
func (a *App) studentsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetStudents(w, r)
	case http.MethodPost:
		a.handleCreateStudent(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// /students/{id} → GET ONE, PUT, DELETE (we use only PUT & DELETE now)
func (a *App) studentByIDHandler(w http.ResponseWriter, r *http.Request) {
	// Extract ID
	idStr := r.URL.Path[len("/students/"):]
	if idStr == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodPut:
		a.handleUpdateStudent(w, r, idStr)
	case http.MethodDelete:
		a.handleDeleteStudent(w, r, idStr)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// GET /students
func (a *App) handleGetStudents(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`
		SELECT id, admission_no, name, class_name, section, phone_no, parent_name, address
		FROM students
		ORDER BY id ASC
	`)
	if err != nil {
		log.Println("query students:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query students"))
		return
	}
	defer rows.Close()

	var list []Student
	for rows.Next() {
		var s Student
		if err := rows.Scan(&s.ID, &s.AdmissionNo, &s.Name, &s.ClassName, &s.Section, &s.Phone, &s.ParentName, &s.Address); err != nil {
			log.Println("scan student:", err)
			continue
		}
		list = append(list, s)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// POST /students
func (a *App) handleCreateStudent(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "" &&
		r.Header.Get("Content-Type") != "application/json" &&
		r.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Content-Type must be application/json"))
		return
	}

	var input struct {
		AdmissionNo string `json:"admission_no"`
		Name        string `json:"name"`
		ClassName   string `json:"class_name"`
		Section     string `json:"section"`
		Phone       string `json:"phone_no"`
		Parent_name string `json:"parent_name"`
		Address     string `json:"address"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	if input.AdmissionNo == "" || input.Name == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("admission_no and name are required"))
		return
	}

	// Insert into DB
	res, err := a.db.Exec(
		`INSERT INTO students (admission_no, name, class_name, section, phone_no, parent_name, address)
         VALUES (?, ?, ?, ?, ?, ?, ?)`,
		input.AdmissionNo,
		input.Name,
		input.ClassName,
		input.Section,
		input.Phone,
		input.Parent_name,
		input.Address,
	)
	if err != nil {
		log.Println("insert student:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to insert student"))
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Println("last insert id:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to get inserted ID"))
		return
	}

	newStudent := Student{
		ID:          int(id),
		AdmissionNo: input.AdmissionNo,
		Name:        input.Name,
		ClassName:   input.ClassName,
		Section:     input.Section,
		Phone:       input.Phone,
		ParentName:  input.Parent_name,
		Address:     input.Address,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(newStudent); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}
func (a *App) handleUpdateStudent(w http.ResponseWriter, r *http.Request, idStr string) {
	var input Student

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	_, err := a.db.Exec(
		`UPDATE students 
         SET admission_no=?, name=?, class_name=?, section=?, phone_no=?, parent_name=?, address=? 
         WHERE id=?`,
		input.AdmissionNo,
		input.Name,
		input.ClassName,
		input.Section,
		input.Phone,
		input.ParentName,
		input.Address,
		idStr,
	)
	if err != nil {
		fmt.Println("update student:", err)
		http.Error(w, "Failed to update student", http.StatusInternalServerError)
		return
	}

	input.ID = atoi(idStr)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(input)
}
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func (a *App) handleDeleteStudent(w http.ResponseWriter, r *http.Request, idStr string) {
	_, err := a.db.Exec("DELETE FROM students WHERE id=?", idStr)
	if err != nil {
		fmt.Println("delete student:", err)
		http.Error(w, "Failed to delete student", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ------------ CLASSES HANDLERS ------------

// /classes → GET (list) and POST (create)
func (a *App) classesHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetClasses(w, r)
	case http.MethodPost:
		a.handleCreateClass(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// GET /classes
func (a *App) handleGetClasses(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`
		SELECT id, name, section
		FROM classes
		ORDER BY name ASC, section ASC
	`)
	if err != nil {
		log.Println("query classes:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query classes"))
		return
	}
	defer rows.Close()

	var list []Class
	for rows.Next() {
		var c Class
		if err := rows.Scan(&c.ID, &c.Name, &c.Section); err != nil {
			log.Println("scan class:", err)
			continue
		}
		list = append(list, c)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// POST /classes
func (a *App) handleCreateClass(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "" &&
		r.Header.Get("Content-Type") != "application/json" &&
		r.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Content-Type must be application/json"))
		return
	}

	var input struct {
		Name    string `json:"name"`
		Section string `json:"section"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	if input.Name == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("name is required"))
		return
	}

	res, err := a.db.Exec(
		`INSERT INTO classes (name, section) VALUES (?, ?)`,
		input.Name,
		input.Section,
	)
	if err != nil {
		log.Println("insert class:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to insert class"))
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Println("last insert id (class):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to get inserted ID"))
		return
	}

	newClass := Class{
		ID:      int(id),
		Name:    input.Name,
		Section: input.Section,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(newClass); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
} // ------------ ATTENDANCE HANDLERS ------------

// /attendance → GET (list) and POST (create)
func (a *App) attendanceHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetAttendance(w, r)
	case http.MethodPost:
		a.handleCreateAttendance(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// GET /attendance
// For now: return all records (you can add filters later with ?date=2025-11-22)
func (a *App) handleGetAttendance(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`
		SELECT id, student_id, date, status, remarks
		FROM attendance
		ORDER BY date DESC, id DESC
	`)
	if err != nil {
		log.Println("query attendance:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query attendance"))
		return
	}
	defer rows.Close()

	var list []Attendance
	for rows.Next() {
		var at Attendance
		if err := rows.Scan(&at.ID, &at.StudentID, &at.Date, &at.Status, &at.Remarks); err != nil {
			log.Println("scan attendance:", err)
			continue
		}
		list = append(list, at)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// POST /attendance
func (a *App) handleCreateAttendance(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "" &&
		r.Header.Get("Content-Type") != "application/json" &&
		r.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Content-Type must be application/json"))
		return
	}

	var input struct {
		LocalID   int    `json:"local_id"`   // from Flutter, but we don't use it in DB
		StudentID int    `json:"student_id"` // whatever Flutter sends
		Date      string `json:"date"`       // ISO string
		Status    string `json:"status"`     // "P"/"A"
		Remarks   string `json:"remarks"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	if input.StudentID == 0 || input.Date == "" || input.Status == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("student_id, date, and status are required"))
		return
	}

	res, err := a.db.Exec(
		`INSERT INTO attendance (student_id, date, status, remarks)
         VALUES (?, ?, ?, ?)`,
		input.StudentID,
		input.Date,
		input.Status,
		input.Remarks,
	)
	if err != nil {
		log.Println("insert attendance:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to insert attendance"))
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Println("last insert id (attendance):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to get inserted ID"))
		return
	}

	newAtt := Attendance{
		ID:        int(id),
		StudentID: input.StudentID,
		Date:      input.Date,
		Status:    input.Status,
		Remarks:   input.Remarks,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(newAtt); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// ------------ STAFF HANDLERS ------------

// /staff → GET (list) and POST (create)
func (a *App) staffHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetStaff(w, r)
	case http.MethodPost:
		a.handleCreateStaff(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// GET /staff
func (a *App) handleGetStaff(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`
		SELECT id, name, role, phone, email, address, salary, join_date, status
		FROM staff
		ORDER BY name ASC
	`)
	if err != nil {
		log.Println("query staff:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query staff"))
		return
	}
	defer rows.Close()

	var list []Staff
	for rows.Next() {
		var s Staff
		if err := rows.Scan(
			&s.ID,
			&s.Name,
			&s.Role,
			&s.Phone,
			&s.Email,
			&s.Address,
			&s.Salary,
			&s.JoinDate,
			&s.Status,
		); err != nil {
			log.Println("scan staff:", err)
			continue
		}
		list = append(list, s)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// POST /staff
func (a *App) handleCreateStaff(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "" &&
		r.Header.Get("Content-Type") != "application/json" &&
		r.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Content-Type must be application/json"))
		return
	}

	// Accept same JSON that Flutter sends, but ignore local_id & server_id
	var input struct {
		LocalID  int     `json:"local_id"`
		ServerID int     `json:"server_id"`
		Name     string  `json:"name"`
		Role     string  `json:"role"`
		Phone    string  `json:"phone"`
		Email    string  `json:"email"`
		Address  string  `json:"address"`
		Salary   float64 `json:"salary"`
		JoinDate string  `json:"join_date"`
		Status   string  `json:"status"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	if input.Name == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("name is required"))
		return
	}
	if input.Status == "" {
		input.Status = "ACTIVE"
	}

	res, err := a.db.Exec(
		`INSERT INTO staff (name, role, phone, email, address, salary, join_date, status)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		input.Name,
		input.Role,
		input.Phone,
		input.Email,
		input.Address,
		input.Salary,
		input.JoinDate,
		input.Status,
	)
	if err != nil {
		log.Println("insert staff:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to insert staff"))
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Println("last insert id (staff):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to get inserted ID"))
		return
	}

	newStaff := Staff{
		ID:       int(id),
		Name:     input.Name,
		Role:     input.Role,
		Phone:    input.Phone,
		Email:    input.Email,
		Address:  input.Address,
		Salary:   input.Salary,
		JoinDate: input.JoinDate,
		Status:   input.Status,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(newStaff); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// ------------ FEE HEADS HANDLERS ------------

// /fee-heads → GET (list) and POST (create)
func (a *App) feeHeadsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetFeeHeads(w, r)
	case http.MethodPost:
		a.handleCreateFeeHead(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// GET /fee-heads
func (a *App) handleGetFeeHeads(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`
        SELECT id, name
        FROM fee_heads
        ORDER BY id ASC
    `)
	if err != nil {
		log.Println("query fee_heads:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query fee_heads"))
		return
	}
	defer rows.Close()

	var list []FeeHead
	for rows.Next() {
		var fh FeeHead
		if err := rows.Scan(&fh.ID, &fh.Name); err != nil {
			log.Println("scan fee_head:", err)
			continue
		}
		list = append(list, fh)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// POST /fee-heads
func (a *App) handleCreateFeeHead(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "" &&
		r.Header.Get("Content-Type") != "application/json" &&
		r.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Content-Type must be application/json"))
		return
	}

	var input struct {
		Name string `json:"name"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	if input.Name == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("name is required"))
		return
	}

	res, err := a.db.Exec(`INSERT INTO fee_heads (name) VALUES (?)`, input.Name)
	if err != nil {
		log.Println("insert fee_head:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to insert fee_head"))
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Println("last insert id (fee_head):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to get inserted ID"))
		return
	}

	fh := FeeHead{ID: int(id), Name: input.Name}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(fh); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// ------------ FEE STRUCTURE HANDLERS ------------

// /fee-structure → GET by class_id
func (a *App) feeStructureHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetFeeStructure(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// GET /fee-structure?class_id=3
func (a *App) handleGetFeeStructure(w http.ResponseWriter, r *http.Request) {
	classIDStr := r.URL.Query().Get("class_id")
	if classIDStr == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("class_id is required"))
		return
	}

	rows, err := a.db.Query(`
        SELECT id, class_id, fee_head_id, amount
        FROM fee_structure
        WHERE class_id = ?
        ORDER BY id ASC
    `, classIDStr)
	if err != nil {
		log.Println("query fee_structure:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query fee_structure"))
		return
	}
	defer rows.Close()

	var list []FeeStructureItem
	for rows.Next() {
		var item FeeStructureItem
		if err := rows.Scan(&item.ID, &item.ClassID, &item.FeeHeadID, &item.Amount); err != nil {
			log.Println("scan fee_structure:", err)
			continue
		}
		list = append(list, item)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}

} // /fee-structure/{classID} → PUT: replace all structure rows for that class
func (a *App) feeStructureByClassHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
		return
	}

	classIDStr := r.URL.Path[len("/fee-structure/"):]
	if classIDStr == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Missing class ID"))
		return
	}

	var body struct {
		Items []struct {
			FeeHeadID int     `json:"fee_head_id"`
			Amount    float64 `json:"amount"`
		} `json:"items"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	tx, err := a.db.Begin()
	if err != nil {
		log.Println("begin tx (fee_structure):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to start transaction"))
		return
	}

	// Delete old structure for this class
	if _, err := tx.Exec(`DELETE FROM fee_structure WHERE class_id = ?`, classIDStr); err != nil {
		tx.Rollback()
		log.Println("delete fee_structure:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to delete old fee_structure"))
		return
	}

	// Insert new items
	for _, it := range body.Items {
		if _, err := tx.Exec(
			`INSERT INTO fee_structure (class_id, fee_head_id, amount) VALUES (?, ?, ?)`,
			classIDStr, it.FeeHeadID, it.Amount,
		); err != nil {
			tx.Rollback()
			log.Println("insert fee_structure:", err)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Failed to insert fee_structure"))
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Println("commit fee_structure tx:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to commit fee_structure"))
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ------------ FEE PAYMENTS HANDLERS ------------

// /fee-payments → GET (by student_id) and POST (create)
func (a *App) feePaymentsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetFeePayments(w, r)
	case http.MethodPost:
		a.handleCreateFeePayment(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
	}
}

// GET /fee-payments?student_id=12
func (a *App) handleGetFeePayments(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	if studentID == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("student_id is required"))
		return
	}

	rows, err := a.db.Query(`
        SELECT id, student_id, date, method, notes, total_amount
        FROM fee_payments
        WHERE student_id = ?
        ORDER BY date DESC, id DESC
    `, studentID)
	if err != nil {
		log.Println("query fee_payments:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query fee_payments"))
		return
	}
	defer rows.Close()

	var payments []FeePayment

	for rows.Next() {
		var p FeePayment
		if err := rows.Scan(&p.ID, &p.StudentID, &p.Date, &p.Method, &p.Notes, &p.Total); err != nil {
			log.Println("scan fee_payment:", err)
			continue
		}

		// Load items for each payment
		itemRows, err := a.db.Query(`
            SELECT id, payment_id, fee_head_id, amount
            FROM fee_payment_items
            WHERE payment_id = ?
        `, p.ID)
		if err != nil {
			log.Println("query fee_payment_items:", err)
			continue
		}

		var items []FeePaymentItem
		for itemRows.Next() {
			var it FeePaymentItem
			if err := itemRows.Scan(&it.ID, &it.PaymentID, &it.FeeHeadID, &it.Amount); err != nil {
				log.Println("scan fee_payment_item:", err)
				continue
			}
			items = append(items, it)
		}
		itemRows.Close()

		p.Items = items
		payments = append(payments, p)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(payments); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// POST /fee-payments
func (a *App) handleCreateFeePayment(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "" &&
		r.Header.Get("Content-Type") != "application/json" &&
		r.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Content-Type must be application/json"))
		return
	}

	var input struct {
		LocalID   int    `json:"local_id"` // from Flutter, not stored
		StudentID int    `json:"student_id"`
		Date      string `json:"date"`
		Method    string `json:"method"`
		Notes     string `json:"notes"`
		Items     []struct {
			FeeHeadID int     `json:"fee_head_id"`
			Amount    float64 `json:"amount"`
		} `json:"items"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid JSON body"))
		return
	}

	if input.StudentID == 0 || input.Date == "" || len(input.Items) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("student_id, date, and items are required"))
		return
	}

	var total float64
	for _, it := range input.Items {
		total += it.Amount
	}

	tx, err := a.db.Begin()
	if err != nil {
		log.Println("begin tx fee_payment:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to start transaction"))
		return
	}

	res, err := tx.Exec(
		`INSERT INTO fee_payments (student_id, date, method, notes, total_amount)
         VALUES (?, ?, ?, ?, ?)`,
		input.StudentID,
		input.Date,
		input.Method,
		input.Notes,
		total,
	)
	if err != nil {
		tx.Rollback()
		log.Println("insert fee_payment:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to insert fee_payment"))
		return
	}

	paymentID, err := res.LastInsertId()
	if err != nil {
		tx.Rollback()
		log.Println("last insert id (fee_payment):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to get payment ID"))
		return
	}

	for _, it := range input.Items {
		if _, err := tx.Exec(
			`INSERT INTO fee_payment_items (payment_id, fee_head_id, amount)
             VALUES (?, ?, ?)`,
			paymentID, it.FeeHeadID, it.Amount,
		); err != nil {
			tx.Rollback()
			log.Println("insert fee_payment_item:", err)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Failed to insert fee_payment_item"))
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Println("commit fee_payment tx:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to commit fee_payment"))
		return
	}

	// Respond with summary (id + total)
	resp := map[string]interface{}{
		"id":           paymentID,
		"student_id":   input.StudentID,
		"total_amount": total,
		"date":         input.Date,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode JSON"))
	}
}

// ------------ FEE SUMMARY HANDLER ------------

// GET /fee/student-summary?student_id=1
func (a *App) studentFeeSummaryHandler(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	if studentID == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("student_id is required"))
		return
	}

	// 1) Overall totals: SUM, COUNT, last date
	var totalPaid float64
	var paymentsCount int
	var lastDate string

	err := a.db.QueryRow(`
		SELECT 
			IFNULL(SUM(total_amount), 0) AS total_paid,
			COUNT(*) AS payments_count,
			IFNULL(MAX(date), '') AS last_payment_date
		FROM fee_payments
		WHERE student_id = ?
	`, studentID).Scan(&totalPaid, &paymentsCount, &lastDate)

	if err != nil {
		log.Println("summary fee_payments:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query summary"))
		return
	}

	// 2) Breakup by fee head
	rows, err := a.db.Query(`
		SELECT 
			fh.id AS fee_head_id,
			fh.name AS fee_head_name,
			IFNULL(SUM(fpi.amount), 0) AS total_amount
		FROM fee_payment_items fpi
		INNER JOIN fee_payments fp ON fp.id = fpi.payment_id
		INNER JOIN fee_heads fh ON fh.id = fpi.fee_head_id
		WHERE fp.student_id = ?
		GROUP BY fh.id, fh.name
		ORDER BY fh.id
	`, studentID)
	if err != nil {
		log.Println("summary by head:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query summary by head"))
		return
	}
	defer rows.Close()

	var byHead []FeeHeadSummary
	for rows.Next() {
		var s FeeHeadSummary
		if err := rows.Scan(&s.FeeHeadID, &s.FeeHeadName, &s.TotalAmount); err != nil {
			log.Println("scan fee head summary:", err)
			continue
		}
		byHead = append(byHead, s)
	}

	summary := StudentFeeSummary{
		StudentID:       atoi(studentID),
		TotalPaid:       totalPaid,
		PaymentsCount:   paymentsCount,
		LastPaymentDate: lastDate,
		ByHead:          byHead,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(summary); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode summary JSON"))
	}
}

// ------------ FEE RECEIPT HANDLER ------------

// GET /fee/receipt/{paymentID}
func (a *App) feeReceiptHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
		return
	}

	// Extract paymentID from path
	// Path: /fee/receipt/10
	paymentIDStr := r.URL.Path[len("/fee/receipt/"):]
	if paymentIDStr == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Missing payment ID"))
		return
	}

	// 1) Load payment row
	var p FeePayment
	err := a.db.QueryRow(`
		SELECT id, student_id, date, method, notes, total_amount
		FROM fee_payments
		WHERE id = ?
	`, paymentIDStr).Scan(
		&p.ID,
		&p.StudentID,
		&p.Date,
		&p.Method,
		&p.Notes,
		&p.Total,
	)
	if err != nil {
		log.Println("query fee_payment (receipt):", err)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("Payment not found"))
		return
	}

	// 2) Load items with fee head name
	rows, err := a.db.Query(`
		SELECT 
			fpi.id,
			fpi.payment_id,
			fpi.fee_head_id,
			fpi.amount,
			fh.name AS fee_head_name
		FROM fee_payment_items fpi
		INNER JOIN fee_heads fh ON fh.id = fpi.fee_head_id
		WHERE fpi.payment_id = ?
	`, paymentIDStr)
	if err != nil {
		log.Println("query fee_payment_items (receipt):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query payment items"))
		return
	}
	defer rows.Close()

	var items []FeePaymentItem
	for rows.Next() {
		var it FeePaymentItem
		if err := rows.Scan(
			&it.ID,
			&it.PaymentID,
			&it.FeeHeadID,
			&it.Amount,
			&it.FeeHeadName,
		); err != nil {
			log.Println("scan receipt item:", err)
			continue
		}
		items = append(items, it)
	}

	p.Items = items

	// 3) Return JSON receipt
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(p); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode receipt JSON"))
	}
}

// Load one fee payment + items for given paymentID
func (a *App) loadFeeReceipt(paymentID string) (*FeePayment, error) {
	var p FeePayment

	// 1) Payment main row
	err := a.db.QueryRow(`
        SELECT id, student_id, date, method, notes, total_amount
        FROM fee_payments
        WHERE id = ?
    `, paymentID).Scan(
		&p.ID,
		&p.StudentID,
		&p.Date,
		&p.Method,
		&p.Notes,
		&p.Total,
	)
	if err != nil {
		return nil, err
	}

	// 2) Items + fee head name
	rows, err := a.db.Query(`
        SELECT 
            fpi.id,
            fpi.payment_id,
            fpi.fee_head_id,
            fpi.amount,
            fh.name AS fee_head_name
        FROM fee_payment_items fpi
        INNER JOIN fee_heads fh ON fh.id = fpi.fee_head_id
        WHERE fpi.payment_id = ?
    `, paymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []FeePaymentItem
	for rows.Next() {
		var it FeePaymentItem
		if err := rows.Scan(
			&it.ID,
			&it.PaymentID,
			&it.FeeHeadID,
			&it.Amount,
			&it.FeeHeadName,
		); err != nil {
			log.Println("scan receipt item:", err)
			continue
		}
		items = append(items, it)
	}

	p.Items = items
	return &p, nil
}

// GET /fee/receipt/{paymentID}/pdf
func (a *App) feeReceiptPDFHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
		return
	}

	// path: /fee/receipt/10/pdf
	basePath := "/fee/receipt/"
	rest := r.URL.Path[len(basePath):] // e.g. "10/pdf"
	if rest == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Missing payment ID"))
		return
	}

	// strip trailing "/pdf"
	const suffix = "/pdf"
	if !strings.HasSuffix(rest, suffix) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid receipt PDF path"))
		return
	}
	paymentIDStr := rest[:len(rest)-len(suffix)]
	if paymentIDStr == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Missing payment ID"))
		return
	}

	// Load receipt data
	receipt, err := a.loadFeeReceipt(paymentIDStr)
	if err != nil {
		log.Println("loadFeeReceipt:", err)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("Receipt not found"))
		return
	}

	// Simple PDF layout
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Fee Receipt", false)
	pdf.AddPage()

	// Header
	pdf.SetFont("Arial", "B", 16)
	pdf.Cell(0, 10, "Institution Name")
	pdf.Ln(8)
	pdf.SetFont("Arial", "", 10)
	pdf.Cell(0, 6, "Address line 1")
	pdf.Ln(5)
	pdf.Cell(0, 6, "Phone: 0000000000")
	pdf.Ln(10)

	// Receipt title
	pdf.SetFont("Arial", "B", 14)
	pdf.Cell(0, 8, fmt.Sprintf("Fee Receipt #%d", receipt.ID))
	pdf.Ln(10)

	// Receipt details
	pdf.SetFont("Arial", "", 11)
	pdf.Cell(0, 6, fmt.Sprintf("Student ID: %d", receipt.StudentID))
	pdf.Ln(6)
	pdf.Cell(0, 6, fmt.Sprintf("Date: %s", receipt.Date))
	pdf.Ln(6)
	if receipt.Method != "" {
		pdf.Cell(0, 6, fmt.Sprintf("Payment Method: %s", receipt.Method))
		pdf.Ln(6)
	}
	if receipt.Notes != "" {
		pdf.MultiCell(0, 6, fmt.Sprintf("Notes: %s", receipt.Notes), "", "L", false)
		pdf.Ln(4)
	}

	// Table header
	pdf.Ln(4)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(80, 8, "Fee Head", "1", 0, "L", false, 0, "")
	pdf.CellFormat(40, 8, "Amount", "1", 0, "R", false, 0, "")
	pdf.Ln(-1)

	// Table rows
	pdf.SetFont("Arial", "", 11)
	for _, it := range receipt.Items {
		head := it.FeeHeadName
		if head == "" {
			head = fmt.Sprintf("Head #%d", it.FeeHeadID)
		}
		pdf.CellFormat(80, 8, head, "1", 0, "L", false, 0, "")
		pdf.CellFormat(40, 8, fmt.Sprintf("%.2f", it.Amount), "1", 0, "R", false, 0, "")
		pdf.Ln(-1)
	}

	// Total
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(80, 8, "Total", "1", 0, "R", false, 0, "")
	pdf.CellFormat(40, 8, fmt.Sprintf("%.2f", receipt.Total), "1", 0, "R", false, 0, "")
	pdf.Ln(12)

	// Thanks line
	pdf.SetFont("Arial", "", 10)
	pdf.Cell(0, 6, "Thank you for your payment.")

	// Output to buffer
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		log.Println("pdf.Output:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to generate PDF"))
		return
	}

	// Send PDF response
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("inline; filename=\"receipt_%s.pdf\"", paymentIDStr))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// ------------ FEE REPORT HANDLER ------------

// GET /reports/fees?from=YYYY-MM-DD&to=YYYY-MM-DD
func (a *App) feeReportHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
		return
	}

	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("from and to query params are required (YYYY-MM-DD)"))
		return
	}

	// 1) Load all fee payments in date range
	rows, err := a.db.Query(`
        SELECT 
            fp.id,
            fp.student_id,
            s.name AS student_name,
            fp.date,
            fp.method,
            fp.total_amount
        FROM fee_payments fp
        LEFT JOIN students s ON s.id = fp.student_id
        WHERE substr(fp.date, 1, 10) BETWEEN ? AND ?
        ORDER BY fp.date ASC, fp.id ASC
    `, from, to)
	if err != nil {
		log.Println("query fee_payments (report):", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query fee payments"))
		return
	}
	defer rows.Close()

	var (
		payments []FeePaymentReportRow
		total    float64
		count    int
	)

	for rows.Next() {
		var row FeePaymentReportRow
		if err := rows.Scan(
			&row.ID,
			&row.StudentID,
			&row.StudentName,
			&row.Date,
			&row.Method,
			&row.TotalAmount,
		); err != nil {
			log.Println("scan fee report row:", err)
			continue
		}
		payments = append(payments, row)
		total += row.TotalAmount
		count++
	}

	report := FeeReport{
		From:        from,
		To:          to,
		TotalAmount: total,
		Count:       count,
		Payments:    payments,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(report); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode report JSON"))
	}
}

// ------------ ATTENDANCE REPORT HANDLER ------------

// GET /reports/attendance?from=YYYY-MM-DD&to=YYYY-MM-DD
// Optional: &class_name=10A  (you can adjust filter later)
func (a *App) attendanceReportHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("Method not allowed"))
		return
	}

	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("from and to query params are required (YYYY-MM-DD)"))
		return
	}

	classNameFilter := r.URL.Query().Get("class_name") // optional

	// Base query
	query := `
        SELECT 
            substr(a.date, 1, 10) AS day,
            s.class_name,
            s.section,
            SUM(CASE WHEN a.status = 'P' THEN 1 ELSE 0 END) AS present_count,
            SUM(CASE WHEN a.status = 'A' THEN 1 ELSE 0 END) AS absent_count
        FROM attendance a
        INNER JOIN students s ON s.id = a.student_id
        WHERE substr(a.date, 1, 10) BETWEEN ? AND ?
    `
	var args []interface{}
	args = append(args, from, to)

	if classNameFilter != "" {
		query += ` AND s.class_name = ?`
		args = append(args, classNameFilter)
	}

	query += `
        GROUP BY day, s.class_name, s.section
        ORDER BY day ASC, s.class_name ASC, s.section ASC
    `

	rows, err := a.db.Query(query, args...)
	if err != nil {
		log.Println("query attendance report:", err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to query attendance report"))
		return
	}
	defer rows.Close()

	var (
		reportRows []AttendanceReportRow
		totalP     int
		totalA     int
	)

	for rows.Next() {
		var row AttendanceReportRow
		if err := rows.Scan(
			&row.Date,
			&row.ClassName,
			&row.Section,
			&row.PresentCount,
			&row.AbsentCount,
		); err != nil {
			log.Println("scan attendance report row:", err)
			continue
		}
		totalP += row.PresentCount
		totalA += row.AbsentCount
		reportRows = append(reportRows, row)
	}

	report := AttendanceReport{
		From:   from,
		To:     to,
		Rows:   reportRows,
		TotalP: totalP,
		TotalA: totalA,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(report); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Failed to encode attendance report JSON"))
	}
}

// ------------ MAIN ------------

func main() {
	// Open DB
	db, err := openDB()
	if err != nil {
		log.Fatal("openDB:", err)
	}
	defer db.Close()

	// Init tables
	if err := initDB(db); err != nil {
		log.Fatal("initDB:", err)
	}

	app := &App{db: db}

	http.HandleFunc("/health", app.healthHandler)
	http.HandleFunc("/students", app.studentsHandler)
	http.HandleFunc("/students/", app.studentByIDHandler)
	http.HandleFunc("/classes", app.classesHandler)
	http.HandleFunc("/attendance", app.attendanceHandler)
	http.HandleFunc("/staff", app.staffHandler)
	http.HandleFunc("/fee-heads", app.feeHeadsHandler)
	http.HandleFunc("/fee-structure", app.feeStructureHandler)
	http.HandleFunc("/fee-structure/", app.feeStructureByClassHandler)
	http.HandleFunc("/fee-payments", app.feePaymentsHandler)
	http.HandleFunc("/fee/student-summary", app.studentFeeSummaryHandler)
	// http.HandleFunc("/fee/receipt/", app.feeReceiptHandler)
	// http.HandleFunc("/fee/receipt/", app.feeReceiptHandler)
	// http.HandleFunc("/fee/receipt/", app.feeReceiptPDFHandler)
	http.HandleFunc("/fee/receipt/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pdf") {
			app.feeReceiptPDFHandler(w, r)
		} else {
			app.feeReceiptHandler(w, r) // your existing JSON one
		}
	})
	http.HandleFunc("/reports/fees", app.feeReportHandler)
	http.HandleFunc("/reports/attendance", app.attendanceReportHandler)

	fmt.Println("Server running on http://localhost:8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatal(err)
	}
}
