package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type OrderStatus string
type Role string
type Permission string

const (
	StatusDraft     OrderStatus = "draft"
	StatusSettled   OrderStatus = "settled"
	StatusPaid      OrderStatus = "paid"
	StatusCancelled OrderStatus = "cancelled"
	StatusRefunded  OrderStatus = "refunded"

	RoleDispatcher Role = "dispatcher"
	RoleFinance    Role = "finance"
	RoleAdmin      Role = "admin"

	PermOrderCreate      Permission = "order:create"
	PermOrderView        Permission = "order:view"
	PermOrderCancel      Permission = "order:cancel"
	PermOrderSettle      Permission = "order:settle"
	PermOrderPay         Permission = "order:pay"
	PermOrderRefund      Permission = "order:refund"
	PermSettlementView   Permission = "settlement:view"
	PermSettlementExport Permission = "settlement:export"
	PermPricingConfig    Permission = "pricing:config"
	PermUserManage       Permission = "user:manage"
	PermUserFreeze       Permission = "user:freeze"
	PermAuditView        Permission = "audit:view"
)

var rolePermissions = map[Role][]Permission{
	RoleDispatcher: {
		PermOrderCreate,
		PermOrderView,
		PermOrderCancel,
	},
	RoleFinance: {
		PermOrderView,
		PermOrderSettle,
		PermOrderPay,
		PermOrderRefund,
		PermSettlementView,
		PermSettlementExport,
		PermAuditView,
	},
	RoleAdmin: {
		PermOrderCreate,
		PermOrderView,
		PermOrderCancel,
		PermOrderSettle,
		PermOrderPay,
		PermOrderRefund,
		PermSettlementView,
		PermSettlementExport,
		PermPricingConfig,
		PermUserManage,
		PermUserFreeze,
		PermAuditView,
	},
}

var roleNames = map[Role]string{
	RoleDispatcher: "调度员",
	RoleFinance:    "财务",
	RoleAdmin:      "管理员",
}

type Order struct {
	ID               string      `json:"id"`
	OrderNo          string      `json:"orderNo"`
	CustomerName     string      `json:"customerName"`
	Origin           string      `json:"origin"`
	Destination      string      `json:"destination"`
	VehicleType      string      `json:"vehicleType"`
	DistanceKM       float64     `json:"distanceKm"`
	WeightKG         float64     `json:"weightKg"`
	Urgent           bool        `json:"urgent"`
	Remark           string      `json:"remark"`
	BaseFee          int         `json:"baseFee"`
	DistanceFee      int         `json:"distanceFee"`
	WeightFee        int         `json:"weightFee"`
	UrgentFee        int         `json:"urgentFee"`
	TotalFee         int         `json:"totalFee"`
	Status           OrderStatus `json:"status"`
	SettlementID     string      `json:"settlementId,omitempty"`
	CreatedAt        time.Time   `json:"createdAt"`
	SettledAt        *time.Time  `json:"settledAt,omitempty"`
	PaidAt           *time.Time  `json:"paidAt,omitempty"`
	CancelledAt      *time.Time  `json:"cancelledAt,omitempty"`
	PaymentMethod    string      `json:"paymentMethod,omitempty"`
	SettlementRemark string      `json:"settlementRemark,omitempty"`
}

type Settlement struct {
	ID            string     `json:"id"`
	SettlementNo  string     `json:"settlementNo"`
	OrderID       string     `json:"orderId"`
	OrderNo       string     `json:"orderNo"`
	CustomerName  string     `json:"customerName"`
	ReceivableFee int        `json:"receivableFee"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	PaidAt        *time.Time `json:"paidAt,omitempty"`
	RefundedAt    *time.Time `json:"refundedAt,omitempty"`
	PaymentMethod string     `json:"paymentMethod,omitempty"`
	Remark        string     `json:"remark,omitempty"`
	RefundReason  string     `json:"refundReason,omitempty"`
	RefundedBy    string     `json:"refundedBy,omitempty"`
}

type AuditLog struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"orderId"`
	UserID    string    `json:"userId,omitempty"`
	UserName  string    `json:"userName,omitempty"`
	Action    string    `json:"action"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type User struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	Name      string    `json:"name"`
	Role      Role      `json:"role"`
	Frozen    bool      `json:"frozen"`
	CreatedAt time.Time `json:"createdAt"`
}

type Session struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type PricingConfig struct {
	BaseFeeByVehicle    map[string]int `json:"baseFeeByVehicle"`
	PerKMRate           int            `json:"perKmRate"`
	WeightFreeLimit     float64        `json:"weightFreeLimit"`
	PerKGOverRate       int            `json:"perKgOverRate"`
	UrgentSurchargeRate float64        `json:"urgentSurchargeRate"`
	UpdatedAt           time.Time      `json:"updatedAt"`
	UpdatedBy           string         `json:"updatedBy"`
}

type StoreData struct {
	Orders        []Order       `json:"orders"`
	Settlements   []Settlement  `json:"settlements"`
	AuditLogs     []AuditLog    `json:"auditLogs"`
	Users         []User        `json:"users"`
	Sessions      []Session     `json:"sessions"`
	PricingConfig PricingConfig `json:"pricingConfig"`
}

type App struct {
	mu       sync.Mutex
	dataFile string
	data     StoreData
}

type createOrderRequest struct {
	CustomerName string  `json:"customerName"`
	Origin       string  `json:"origin"`
	Destination  string  `json:"destination"`
	VehicleType  string  `json:"vehicleType"`
	DistanceKM   float64 `json:"distanceKm"`
	WeightKG     float64 `json:"weightKg"`
	Urgent       bool    `json:"urgent"`
	Remark       string  `json:"remark"`
}

type settleRequest struct {
	Remark string `json:"remark"`
}

type payRequest struct {
	PaymentMethod string `json:"paymentMethod"`
}

type refundRequest struct {
	Reason string `json:"reason"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type createUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Role     Role   `json:"role"`
}

type updateUserRoleRequest struct {
	Role Role `json:"role"`
}

type updatePricingRequest struct {
	BaseFeeByVehicle    map[string]int `json:"baseFeeByVehicle"`
	PerKMRate           int            `json:"perKmRate"`
	WeightFreeLimit     float64        `json:"weightFreeLimit"`
	PerKGOverRate       int            `json:"perKgOverRate"`
	UrgentSurchargeRate float64        `json:"urgentSurchargeRate"`
}

type authContext struct {
	UserID   string
	Username string
	Name     string
	Role     Role
	Session  Session
}

type contextKey string

const authContextKey contextKey = "auth"

func main() {
	dataFile := os.Getenv("CITY_BILLING_DATA")
	if dataFile == "" {
		dataFile = filepath.Join(".", "data.json")
	}

	app := &App{dataFile: dataFile}
	if err := app.load(); err != nil {
		log.Fatalf("load data: %v", err)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/auth/login", app.handleLogin)
	mux.HandleFunc("/api/auth/logout", app.handleLogout)
	mux.HandleFunc("/api/auth/me", app.handleMe)
	mux.HandleFunc("/api/auth/permissions", app.handlePermissions)

	mux.HandleFunc("/api/overview", app.withAuth(app.handleOverview, PermOrderView))
	mux.HandleFunc("/api/orders", app.withAuth(app.handleOrders, PermOrderView, PermOrderCreate))
	mux.HandleFunc("/api/orders/", app.withAuth(app.handleOrderAction, PermOrderView))
	mux.HandleFunc("/api/settlements", app.withAuth(app.handleSettlements, PermSettlementView))
	mux.HandleFunc("/api/settlements/export", app.withAuth(app.handleExportSettlements, PermSettlementExport))
	mux.HandleFunc("/api/audit-logs", app.withAuth(app.handleAuditLogs, PermAuditView))

	mux.HandleFunc("/api/pricing", app.withAuth(app.handlePricing, PermPricingConfig))
	mux.HandleFunc("/api/users", app.withAuth(app.handleUsers, PermUserManage))
	mux.HandleFunc("/api/users/", app.withAuth(app.handleUserAction, PermUserManage, PermUserFreeze))

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	frontendDir := filepath.Clean(filepath.Join(filepath.Dir(exePath), "..", "frontend"))
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	addr := "127.0.0.1:8327"
	log.Printf("city billing service listening on http://%s", addr)
	if err := http.ListenAndServe(addr, withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func (a *App) load() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	content, err := os.ReadFile(a.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now()
		a.data = StoreData{
			Orders: []Order{
				newSeedOrder("ORD-20260619-001", "星河便利店", "成都高新区仓", "天府三街门店", "van", 18.4, 320, false, now.Add(-3*time.Hour)),
				newSeedOrder("ORD-20260619-002", "锦城生鲜", "龙泉分拨中心", "春熙路前置仓", "truck", 31.2, 860, true, now.Add(-90*time.Minute)),
			},
			Settlements: []Settlement{},
			AuditLogs:   []AuditLog{},
			Users: []User{
				{
					ID:        newID("usr"),
					Username:  "admin",
					Password:  hashPassword("admin123"),
					Name:      "系统管理员",
					Role:      RoleAdmin,
					Frozen:    false,
					CreatedAt: now,
				},
				{
					ID:        newID("usr"),
					Username:  "finance",
					Password:  hashPassword("finance123"),
					Name:      "财务人员",
					Role:      RoleFinance,
					Frozen:    false,
					CreatedAt: now,
				},
				{
					ID:        newID("usr"),
					Username:  "dispatcher",
					Password:  hashPassword("dispatcher123"),
					Name:      "调度员",
					Role:      RoleDispatcher,
					Frozen:    false,
					CreatedAt: now,
				},
			},
			Sessions: []Session{},
			PricingConfig: PricingConfig{
				BaseFeeByVehicle: map[string]int{
					"bike":  1500,
					"van":   2800,
					"truck": 4600,
				},
				PerKMRate:           420,
				WeightFreeLimit:     100,
				PerKGOverRate:       8,
				UrgentSurchargeRate: 0.18,
				UpdatedAt:           now,
				UpdatedBy:           "system",
			},
		}
		for i := range a.data.Orders {
			a.data.Orders[i].ID = newID("ord")
			applyPricing(&a.data.Orders[i], a.data.PricingConfig)
			a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
				ID:        newID("log"),
				OrderID:   a.data.Orders[i].ID,
				Action:    "seed",
				Message:   "初始化演示订单",
				CreatedAt: a.data.Orders[i].CreatedAt,
			})
		}
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		a.data = StoreData{}
		return nil
	}
	return json.Unmarshal(content, &a.data)
}

func hashPassword(password string) string {
	hash := sha256.Sum256([]byte(password + "citybill_salt_2026"))
	return hex.EncodeToString(hash[:])
}

func verifyPassword(password, hash string) bool {
	return hashPassword(password) == hash
}

func hasPermission(role Role, perm Permission) bool {
	perms, ok := rolePermissions[role]
	if !ok {
		return false
	}
	for _, p := range perms {
		if p == perm {
			return true
		}
	}
	return false
}

func (a *App) getSession(r *http.Request) *Session {
	token := r.Header.Get("Authorization")
	if token == "" {
		cookie, err := r.Cookie("session_token")
		if err == nil {
			token = cookie.Value
		}
	}
	if strings.HasPrefix(token, "Bearer ") {
		token = strings.TrimPrefix(token, "Bearer ")
	}
	if token == "" {
		return nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now()
	for i := range a.data.Sessions {
		if a.data.Sessions[i].Token == token && a.data.Sessions[i].ExpiresAt.After(now) {
			return &a.data.Sessions[i]
		}
	}
	return nil
}

func (a *App) getUserByID(userID string) *User {
	for i := range a.data.Users {
		if a.data.Users[i].ID == userID {
			return &a.data.Users[i]
		}
	}
	return nil
}

func (a *App) withAuth(next http.HandlerFunc, requiredPerms ...Permission) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session := a.getSession(r)
		if session == nil {
			writeError(w, http.StatusUnauthorized, "未登录或会话已过期")
			return
		}

		a.mu.Lock()
		user := a.getUserByID(session.UserID)
		a.mu.Unlock()

		if user == nil {
			writeError(w, http.StatusUnauthorized, "用户不存在")
			return
		}
		if user.Frozen {
			writeError(w, http.StatusForbidden, "账户已被冻结")
			return
		}
		if user.Role != session.Role {
			writeError(w, http.StatusForbidden, "角色信息已变更，请重新登录")
			return
		}

		if len(requiredPerms) > 0 {
			hasAnyPerm := false
			for _, perm := range requiredPerms {
				if hasPermission(user.Role, perm) {
					hasAnyPerm = true
					break
				}
			}
			if !hasAnyPerm {
				writeError(w, http.StatusForbidden, "权限不足，无法执行此操作")
				return
			}
		}

		ctx := r.Context()
		ctx = context.WithValue(ctx, authContextKey, authContext{
			UserID:   user.ID,
			Username: user.Username,
			Name:     user.Name,
			Role:     user.Role,
			Session:  *session,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func getAuth(r *http.Request) *authContext {
	ctx := r.Context().Value(authContextKey)
	if ctx == nil {
		return nil
	}
	ac, ok := ctx.(authContext)
	if !ok {
		return nil
	}
	return &ac
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	var user *User
	for i := range a.data.Users {
		if a.data.Users[i].Username == req.Username {
			user = &a.data.Users[i]
			break
		}
	}

	if user == nil || !verifyPassword(req.Password, user.Password) {
		writeError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	if user.Frozen {
		writeError(w, http.StatusForbidden, "账户已被冻结，请联系管理员")
		return
	}

	for i := range a.data.Sessions {
		if a.data.Sessions[i].UserID == user.ID {
			a.data.Sessions = append(a.data.Sessions[:i], a.data.Sessions[i+1:]...)
			break
		}
	}

	now := time.Now()
	session := Session{
		Token:     newID("tok"),
		UserID:    user.ID,
		Username:  user.Username,
		Name:      user.Name,
		Role:      user.Role,
		CreatedAt: now,
		ExpiresAt: now.Add(8 * time.Hour),
	}
	a.data.Sessions = append(a.data.Sessions, session)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存会话失败")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    session.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Expires:  session.ExpiresAt,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"token":       session.Token,
		"userId":      user.ID,
		"username":    user.Username,
		"name":        user.Name,
		"role":        user.Role,
		"roleName":    roleNames[user.Role],
		"permissions": rolePermissions[user.Role],
		"expiresAt":   session.ExpiresAt,
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	session := a.getSession(r)
	if session == nil {
		writeJSON(w, http.StatusOK, map[string]string{"message": "已登出"})
		return
	}

	a.mu.Lock()
	for i := range a.data.Sessions {
		if a.data.Sessions[i].Token == session.Token {
			a.data.Sessions = append(a.data.Sessions[:i], a.data.Sessions[i+1:]...)
			break
		}
	}
	_ = a.saveLocked()
	a.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})

	writeJSON(w, http.StatusOK, map[string]string{"message": "已登出"})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	auth := getAuth(r)
	if auth == nil {
		writeError(w, http.StatusUnauthorized, "未登录")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"userId":      auth.UserID,
		"username":    auth.Username,
		"name":        auth.Name,
		"role":        auth.Role,
		"roleName":    roleNames[auth.Role],
		"permissions": rolePermissions[auth.Role],
	})
}

func (a *App) handlePermissions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	auth := getAuth(r)
	if auth == nil {
		writeError(w, http.StatusUnauthorized, "未登录")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"role":        auth.Role,
		"roleName":    roleNames[auth.Role],
		"permissions": rolePermissions[auth.Role],
	})
}

func newSeedOrder(orderNo, customer, origin, destination, vehicle string, distance, weight float64, urgent bool, createdAt time.Time) Order {
	order := Order{
		OrderNo:      orderNo,
		CustomerName: customer,
		Origin:       origin,
		Destination:  destination,
		VehicleType:  vehicle,
		DistanceKM:   distance,
		WeightKG:     weight,
		Urgent:       urgent,
		Status:       StatusDraft,
		CreatedAt:    createdAt,
		Remark:       "种子演示数据",
	}
	return order
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	auth := getAuth(r)
	a.mu.Lock()
	defer a.mu.Unlock()

	var totalOrders, draftOrders, settledOrders, paidOrders, cancelledOrders int
	var receivable, paid int
	for _, order := range a.data.Orders {
		totalOrders++
		switch order.Status {
		case StatusDraft:
			draftOrders++
			receivable += order.TotalFee
		case StatusSettled:
			settledOrders++
			receivable += order.TotalFee
		case StatusPaid:
			paidOrders++
			paid += order.TotalFee
		case StatusCancelled:
			cancelledOrders++
		}
	}

	result := map[string]any{
		"totalOrders":     totalOrders,
		"draftOrders":     draftOrders,
		"cancelledOrders": cancelledOrders,
	}

	if auth != nil && (hasPermission(auth.Role, PermSettlementView) ||
		hasPermission(auth.Role, PermOrderSettle) ||
		hasPermission(auth.Role, PermOrderPay)) {
		result["settledOrders"] = settledOrders
		result["paidOrders"] = paidOrders
		result["receivableFee"] = receivable
		result["paidFee"] = paid
	}

	writeJSON(w, http.StatusOK, result)
}

func (a *App) handleOrders(w http.ResponseWriter, r *http.Request) {
	auth := getAuth(r)
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		orders := append([]Order(nil), a.data.Orders...)
		a.mu.Unlock()
		sort.Slice(orders, func(i, j int) bool {
			return orders[i].CreatedAt.After(orders[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, orders)
	case http.MethodPost:
		if auth == nil || !hasPermission(auth.Role, PermOrderCreate) {
			writeError(w, http.StatusForbidden, "权限不足，无法创建订单")
			return
		}
		var req createOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		a.mu.Lock()
		pricing := a.data.PricingConfig
		a.mu.Unlock()
		order, err := buildOrder(req, pricing)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.mu.Lock()
		a.data.Orders = append(a.data.Orders, order)
		a.appendAuditWithUserLocked(order.ID, auth.UserID, auth.Name, "create", "创建订单并完成自动计费")
		err = a.saveLocked()
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存订单失败")
			return
		}
		writeJSON(w, http.StatusCreated, order)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleOrderAction(w http.ResponseWriter, r *http.Request) {
	auth := getAuth(r)
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/orders/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "settle":
		if auth == nil || !hasPermission(auth.Role, PermOrderSettle) {
			writeError(w, http.StatusForbidden, "权限不足，无法生成结算单")
			return
		}
		var req settleRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.settleOrder(w, id, req.Remark, auth)
	case "pay":
		if auth == nil || !hasPermission(auth.Role, PermOrderPay) {
			writeError(w, http.StatusForbidden, "权限不足，无法确认收款")
			return
		}
		var req payRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.payOrder(w, id, req.PaymentMethod, auth)
	case "cancel":
		if auth == nil || !hasPermission(auth.Role, PermOrderCancel) {
			writeError(w, http.StatusForbidden, "权限不足，无法取消订单")
			return
		}
		a.cancelOrder(w, id, auth)
	case "refund":
		if auth == nil || !hasPermission(auth.Role, PermOrderRefund) {
			writeError(w, http.StatusForbidden, "权限不足，无法审批退款")
			return
		}
		var req refundRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.refundOrder(w, id, req.Reason, auth)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) settleOrder(w http.ResponseWriter, orderID, remark string, auth *authContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusDraft {
		writeError(w, http.StatusConflict, "只有待结算订单可以生成结算单")
		return
	}
	now := time.Now()
	settlement := Settlement{
		ID:            newID("set"),
		SettlementNo:  nextBizNo("SET"),
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		CustomerName:  order.CustomerName,
		ReceivableFee: order.TotalFee,
		Status:        "unpaid",
		CreatedAt:     now,
		Remark:        strings.TrimSpace(remark),
	}
	order.Status = StatusSettled
	order.SettlementID = settlement.ID
	order.SettledAt = &now
	order.SettlementRemark = settlement.Remark
	a.data.Settlements = append(a.data.Settlements, settlement)
	a.appendAuditWithUserLocked(order.ID, auth.UserID, auth.Name, "settle", "生成结算单 "+settlement.SettlementNo)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存结算单失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order, "settlement": settlement})
}

func (a *App) payOrder(w http.ResponseWriter, orderID, paymentMethod string, auth *authContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusSettled {
		writeError(w, http.StatusConflict, "只有已出结算单的订单可以确认收款")
		return
	}
	paymentMethod = strings.TrimSpace(paymentMethod)
	if paymentMethod == "" {
		writeError(w, http.StatusBadRequest, "请选择收款方式")
		return
	}

	now := time.Now()
	order.Status = StatusPaid
	order.PaidAt = &now
	order.PaymentMethod = paymentMethod

	for i := range a.data.Settlements {
		if a.data.Settlements[i].ID == order.SettlementID {
			a.data.Settlements[i].Status = "paid"
			a.data.Settlements[i].PaidAt = &now
			a.data.Settlements[i].PaymentMethod = paymentMethod
			break
		}
	}
	a.appendAuditWithUserLocked(order.ID, auth.UserID, auth.Name, "pay", "确认收款："+paymentMethod)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存收款状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) cancelOrder(w http.ResponseWriter, orderID string, auth *authContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status == StatusPaid {
		writeError(w, http.StatusConflict, "已收款订单不能取消")
		return
	}
	if order.Status == StatusCancelled {
		writeError(w, http.StatusConflict, "订单已取消")
		return
	}
	now := time.Now()
	order.Status = StatusCancelled
	order.CancelledAt = &now
	a.appendAuditWithUserLocked(order.ID, auth.UserID, auth.Name, "cancel", "取消订单")

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存取消状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) refundOrder(w http.ResponseWriter, orderID, reason string, auth *authContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusPaid {
		writeError(w, http.StatusConflict, "只有已收款订单可以申请退款")
		return
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		writeError(w, http.StatusBadRequest, "请填写退款原因")
		return
	}

	now := time.Now()
	order.Status = StatusRefunded

	for i := range a.data.Settlements {
		if a.data.Settlements[i].ID == order.SettlementID {
			a.data.Settlements[i].Status = "refunded"
			a.data.Settlements[i].RefundedAt = &now
			a.data.Settlements[i].RefundReason = reason
			a.data.Settlements[i].RefundedBy = auth.Name
			break
		}
	}
	a.appendAuditWithUserLocked(order.ID, auth.UserID, auth.Name, "refund", "退款审批通过："+reason)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存退款状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) handleSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	settlements := append([]Settlement(nil), a.data.Settlements...)
	a.mu.Unlock()
	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].CreatedAt.After(settlements[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, settlements)
}

func (a *App) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	logs := append([]AuditLog(nil), a.data.AuditLogs...)
	a.mu.Unlock()
	sort.Slice(logs, func(i, j int) bool {
		return logs[i].CreatedAt.After(logs[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, logs)
}

func (a *App) handleExportSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	a.mu.Lock()
	settlements := append([]Settlement(nil), a.data.Settlements...)
	a.mu.Unlock()

	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].CreatedAt.After(settlements[j].CreatedAt)
	})

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=settlements.csv")
	w.WriteHeader(http.StatusOK)

	var csvContent = "结算单号,订单号,客户名称,应收金额,状态,收款方式,创建时间,收款时间,备注\n"
	for _, s := range settlements {
		status := s.Status
		if s.Status == "paid" {
			status = "已收款"
		} else if s.Status == "unpaid" {
			status = "待收款"
		} else if s.Status == "refunded" {
			status = "已退款"
		}
		paidAt := ""
		if s.PaidAt != nil {
			paidAt = s.PaidAt.Format("2006-01-02 15:04:05")
		}
		csvContent += fmt.Sprintf("%s,%s,%s,%.2f,%s,%s,%s,%s,%s\n",
			s.SettlementNo,
			s.OrderNo,
			s.CustomerName,
			float64(s.ReceivableFee)/100,
			status,
			s.PaymentMethod,
			s.CreatedAt.Format("2006-01-02 15:04:05"),
			paidAt,
			strings.ReplaceAll(s.Remark, ",", "，"),
		)
	}
	w.Write([]byte("\xEF\xBB\xBF"))
	w.Write([]byte(csvContent))
}

func (a *App) handlePricing(w http.ResponseWriter, r *http.Request) {
	auth := getAuth(r)
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		pricing := a.data.PricingConfig
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, pricing)
	case http.MethodPost, http.MethodPut:
		if auth == nil || !hasPermission(auth.Role, PermPricingConfig) {
			writeError(w, http.StatusForbidden, "权限不足，无法修改费率配置")
			return
		}
		var req updatePricingRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		if req.BaseFeeByVehicle == nil || len(req.BaseFeeByVehicle) == 0 {
			writeError(w, http.StatusBadRequest, "车型基础费用不能为空")
			return
		}
		if req.PerKMRate <= 0 || req.WeightFreeLimit < 0 || req.PerKGOverRate <= 0 || req.UrgentSurchargeRate < 0 {
			writeError(w, http.StatusBadRequest, "费率参数不正确")
			return
		}

		a.mu.Lock()
		a.data.PricingConfig = PricingConfig{
			BaseFeeByVehicle:    req.BaseFeeByVehicle,
			PerKMRate:           req.PerKMRate,
			WeightFreeLimit:     req.WeightFreeLimit,
			PerKGOverRate:       req.PerKGOverRate,
			UrgentSurchargeRate: req.UrgentSurchargeRate,
			UpdatedAt:           time.Now(),
			UpdatedBy:           auth.Name,
		}
		a.appendAuditWithUserLocked("", auth.UserID, auth.Name, "pricing", "更新费率配置")
		err := a.saveLocked()
		a.mu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存费率配置失败")
			return
		}
		writeJSON(w, http.StatusOK, a.data.PricingConfig)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleUsers(w http.ResponseWriter, r *http.Request) {
	auth := getAuth(r)
	switch r.Method {
	case http.MethodGet:
		if auth == nil || !hasPermission(auth.Role, PermUserManage) {
			writeError(w, http.StatusForbidden, "权限不足，无法查看用户")
			return
		}
		a.mu.Lock()
		users := make([]User, len(a.data.Users))
		copy(users, a.data.Users)
		a.mu.Unlock()
		for i := range users {
			users[i].Password = ""
		}
		sort.Slice(users, func(i, j int) bool {
			return users[i].CreatedAt.After(users[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, users)
	case http.MethodPost:
		if auth == nil || !hasPermission(auth.Role, PermUserManage) {
			writeError(w, http.StatusForbidden, "权限不足，无法创建用户")
			return
		}
		var req createUserRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		req.Name = strings.TrimSpace(req.Name)
		if req.Username == "" || req.Password == "" || req.Name == "" {
			writeError(w, http.StatusBadRequest, "用户名、密码、姓名不能为空")
			return
		}
		if req.Role != RoleDispatcher && req.Role != RoleFinance && req.Role != RoleAdmin {
			writeError(w, http.StatusBadRequest, "角色不正确")
			return
		}

		a.mu.Lock()
		for _, u := range a.data.Users {
			if u.Username == req.Username {
				a.mu.Unlock()
				writeError(w, http.StatusConflict, "用户名已存在")
				return
			}
		}
		user := User{
			ID:        newID("usr"),
			Username:  req.Username,
			Password:  hashPassword(req.Password),
			Name:      req.Name,
			Role:      req.Role,
			Frozen:    false,
			CreatedAt: time.Now(),
		}
		a.data.Users = append(a.data.Users, user)
		a.appendAuditWithUserLocked("", auth.UserID, auth.Name, "user_create", fmt.Sprintf("创建用户：%s（%s）", user.Username, roleNames[user.Role]))
		err := a.saveLocked()
		a.mu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存用户失败")
			return
		}
		user.Password = ""
		writeJSON(w, http.StatusCreated, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleUserAction(w http.ResponseWriter, r *http.Request) {
	auth := getAuth(r)
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/users/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	userID, action := parts[0], parts[1]

	if userID == auth.UserID && (action == "freeze" || action == "unfreeze" || action == "delete") {
		writeError(w, http.StatusForbidden, "不能对自己执行此操作")
		return
	}

	a.mu.Lock()
	idx := -1
	for i := range a.data.Users {
		if a.data.Users[i].ID == userID {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	user := &a.data.Users[idx]

	switch action {
	case "role":
		if r.Method != http.MethodPost {
			a.mu.Unlock()
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if auth == nil || !hasPermission(auth.Role, PermUserManage) {
			a.mu.Unlock()
			writeError(w, http.StatusForbidden, "权限不足，无法修改角色")
			return
		}
		var req updateUserRoleRequest
		a.mu.Unlock()
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		if req.Role != RoleDispatcher && req.Role != RoleFinance && req.Role != RoleAdmin {
			writeError(w, http.StatusBadRequest, "角色不正确")
			return
		}
		a.mu.Lock()
		oldRole := user.Role
		a.data.Users[idx].Role = req.Role
		for i := range a.data.Sessions {
			if a.data.Sessions[i].UserID == userID {
				a.data.Sessions = append(a.data.Sessions[:i], a.data.Sessions[i+1:]...)
				break
			}
		}
		a.appendAuditWithUserLocked("", auth.UserID, auth.Name, "user_role",
			fmt.Sprintf("修改用户角色：%s（%s → %s）", user.Username, roleNames[oldRole], roleNames[req.Role]))
		err := a.saveLocked()
		a.mu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存失败")
			return
		}
		a.data.Users[idx].Password = ""
		writeJSON(w, http.StatusOK, a.data.Users[idx])
	case "freeze":
		if r.Method != http.MethodPost {
			a.mu.Unlock()
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if auth == nil || !hasPermission(auth.Role, PermUserFreeze) {
			a.mu.Unlock()
			writeError(w, http.StatusForbidden, "权限不足，无法冻结账户")
			return
		}
		if user.Frozen {
			a.mu.Unlock()
			writeError(w, http.StatusConflict, "账户已冻结")
			return
		}
		a.data.Users[idx].Frozen = true
		for i := range a.data.Sessions {
			if a.data.Sessions[i].UserID == userID {
				a.data.Sessions = append(a.data.Sessions[:i], a.data.Sessions[i+1:]...)
				break
			}
		}
		a.appendAuditWithUserLocked("", auth.UserID, auth.Name, "user_freeze",
			fmt.Sprintf("冻结用户：%s", user.Username))
		err := a.saveLocked()
		a.mu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存失败")
			return
		}
		a.data.Users[idx].Password = ""
		writeJSON(w, http.StatusOK, a.data.Users[idx])
	case "unfreeze":
		if r.Method != http.MethodPost {
			a.mu.Unlock()
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if auth == nil || !hasPermission(auth.Role, PermUserFreeze) {
			a.mu.Unlock()
			writeError(w, http.StatusForbidden, "权限不足，无法解冻账户")
			return
		}
		if !user.Frozen {
			a.mu.Unlock()
			writeError(w, http.StatusConflict, "账户未冻结")
			return
		}
		a.data.Users[idx].Frozen = false
		a.appendAuditWithUserLocked("", auth.UserID, auth.Name, "user_unfreeze",
			fmt.Sprintf("解冻用户：%s", user.Username))
		err := a.saveLocked()
		a.mu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存失败")
			return
		}
		a.data.Users[idx].Password = ""
		writeJSON(w, http.StatusOK, a.data.Users[idx])
	default:
		a.mu.Unlock()
		writeError(w, http.StatusNotFound, "not found")
	}
}

func buildOrder(req createOrderRequest, pricing PricingConfig) (Order, error) {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.Origin = strings.TrimSpace(req.Origin)
	req.Destination = strings.TrimSpace(req.Destination)
	req.VehicleType = strings.TrimSpace(req.VehicleType)
	if req.CustomerName == "" || req.Origin == "" || req.Destination == "" {
		return Order{}, errors.New("客户、起点和终点都不能为空")
	}
	if req.VehicleType == "" {
		req.VehicleType = "van"
	}
	if req.DistanceKM <= 0 {
		return Order{}, errors.New("配送公里数必须大于 0")
	}
	if req.WeightKG <= 0 {
		return Order{}, errors.New("货物重量必须大于 0")
	}
	order := Order{
		ID:           newID("ord"),
		OrderNo:      nextBizNo("ORD"),
		CustomerName: req.CustomerName,
		Origin:       req.Origin,
		Destination:  req.Destination,
		VehicleType:  req.VehicleType,
		DistanceKM:   req.DistanceKM,
		WeightKG:     req.WeightKG,
		Urgent:       req.Urgent,
		Remark:       strings.TrimSpace(req.Remark),
		Status:       StatusDraft,
		CreatedAt:    time.Now(),
	}
	applyPricing(&order, pricing)
	return order, nil
}

func applyPricing(order *Order, pricing PricingConfig) {
	base, ok := pricing.BaseFeeByVehicle[order.VehicleType]
	if !ok {
		base = pricing.BaseFeeByVehicle["van"]
		order.VehicleType = "van"
	}
	order.BaseFee = base
	order.DistanceFee = int(math.Round(order.DistanceKM * float64(pricing.PerKMRate)))
	overWeight := math.Max(0, order.WeightKG-pricing.WeightFreeLimit)
	order.WeightFee = int(math.Round(overWeight * float64(pricing.PerKGOverRate)))
	if order.Urgent {
		order.UrgentFee = int(math.Round(float64(order.BaseFee+order.DistanceFee+order.WeightFee) * pricing.UrgentSurchargeRate))
	}
	order.TotalFee = order.BaseFee + order.DistanceFee + order.WeightFee + order.UrgentFee
}

func (a *App) findOrderIndex(id string) int {
	for i := range a.data.Orders {
		if a.data.Orders[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) appendAuditLocked(orderID, action, message string) {
	a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
		ID:        newID("log"),
		OrderID:   orderID,
		Action:    action,
		Message:   message,
		CreatedAt: time.Now(),
	})
}

func (a *App) appendAuditWithUserLocked(orderID, userID, userName, action, message string) {
	a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
		ID:        newID("log"),
		OrderID:   orderID,
		UserID:    userID,
		UserName:  userName,
		Action:    action,
		Message:   message,
		CreatedAt: time.Now(),
	})
}

func (a *App) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.dataFile, content, 0644)
}

func nextBizNo(prefix string) string {
	return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102-150405"), time.Now().Nanosecond()%10000)
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
