package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"kicau.cloud/control/db/queries"
	"kicau.cloud/control/internal/apperror"
	"kicau.cloud/control/internal/delivery"
	"kicau.cloud/control/internal/identity/model"
	"kicau.cloud/control/internal/identity/repository"
	"kicau.cloud/control/internal/infra/postgres"
)

func TestRoleConsolidationMigration(t *testing.T) {
	ctx, db, cloud := newIntegrationCloud(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(direction string) {
		t.Helper()
		sql, err := os.ReadFile("../../db/migrations/026_consolidate_user_roles." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	assert := func(sql string, args ...any) {
		t.Helper()
		var ok bool
		if err := db.QueryRow(ctx, sql, args...).Scan(&ok); err != nil || !ok {
			t.Fatalf("expected %s: %v", sql, err)
		}
	}
	router := delivery.Router(delivery.Options{RequestTimeout: 5 * time.Second}, cloud.Handlers)
	assertReadiness := func(status int) {
		t.Helper()
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if res.Code != status {
			t.Fatalf("readiness got %d, want %d", res.Code, status)
		}
	}

	apply("down")
	assertReadiness(http.StatusServiceUnavailable)
	var readiness map[string]bool
	if err := db.QueryRow(ctx, queries.Get("SchemaReady")).Scan(&readiness); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected readiness to reject schema 025: %v", err)
	}
	exec(`SELECT set_config('app.actor_id', '26001', true);
		INSERT INTO iam.users (id, name) VALUES (26001, 'Legacy account');
		INSERT INTO asset.arenas (id, name) VALUES (26001, 'Arena A'), (26002, 'Arena B')`)
	exec("SET ROLE kicau_cloud_app")
	exec(`INSERT INTO iam.user_roles (user_id, role_id)
		SELECT 26001, id FROM iam.roles WHERE name = 'PESERTA_LOMBA'`)
	exec("RESET ROLE")
	exec(`INSERT INTO iam.arena_user_roles (id, arena_id, user_id, role_id)
		SELECT a.id, a.id, 26001, r.id FROM asset.arenas a CROSS JOIN iam.roles r
		WHERE a.id IN (26001, 26002) AND r.name = 'PESERTA_LOMBA'`)

	apply("up")
	assertReadiness(http.StatusOK)
	assert("SELECT to_regclass('iam.user_roles') IS NULL")
	assert("SELECT count(*) = 3 FROM iam.arena_user_roles WHERE user_id = 26001")
	_, err := db.Exec(ctx, `INSERT INTO iam.arena_user_roles (arena_id, user_id, role_id)
		SELECT arena_id, user_id, role_id FROM iam.arena_user_roles WHERE user_id = 26001 AND arena_id IS NULL`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("duplicate global assignment: %v", err)
	}

	store := &postgres.Store{Pool: cloud.Database}
	users := repository.NewUserRepository(store)
	profile, err := users.GetProfile(ctx, "26001")
	if err != nil || len(profile.Roles) != 1 || profile.Roles[0] != model.RolePesertaLomba || len(profile.ArenaRoles) != 2 {
		t.Fatalf("unexpected migrated profile: %#v, %v", profile, err)
	}
	replacement := []string{model.RolePemilikBurung}
	if _, err := cloud.User.Update(ctx, "26001", "26001", &model.UpdateUserRequest{
		ExpectedVersion: profile.Version + 1,
		Roles:           &replacement,
	}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("expected a version mismatch to reject the role update: %v", err)
	}
	assert(`SELECT count(*) = 1 FROM iam.arena_user_roles a JOIN iam.roles r ON r.id = a.role_id
		WHERE a.user_id = 26001 AND a.arena_id IS NULL AND r.name = 'PESERTA_LOMBA'`)
	if _, err := cloud.User.Update(ctx, "26001", "26001", &model.UpdateUserRequest{
		ExpectedVersion: profile.Version,
		Roles:           &replacement,
	}); err != nil {
		t.Fatal(err)
	}
	apply("down")
	assert(`SELECT count(*) = 1 FROM iam.user_roles a JOIN iam.roles r ON r.id = a.role_id
		WHERE a.user_id = 26001 AND r.name = 'PEMILIK_BURUNG'`)
	assert(`SELECT count(*) = 2 FROM iam.arena_user_roles a JOIN iam.roles r ON r.id = a.role_id
		WHERE a.user_id = 26001 AND a.arena_id = a.id AND r.name = 'PESERTA_LOMBA'`)
}

func TestRoleConsolidationSeeds(t *testing.T) {
	ctx, db, cloud := newIntegrationCloud(t)
	for range 2 {
		for _, name := range []string{"local_superadmin", "mock_data"} {
			sql, err := os.ReadFile("../../db/seeds/" + name + ".sql")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(ctx, "BEGIN;\n"+string(sql)+"\nCOMMIT;"); err != nil {
				t.Fatalf("seed %s: %v", name, err)
			}
		}
	}
	pre, err := cloud.Auth.Login(ctx, model.LoginRequest{
		Email: "superadmin@mock.kicau.test", Password: "KicauMock2026!", DeviceID: "role-026-superadmin",
	})
	if err != nil || len(pre.AccessibleScopes) != 1 || pre.AccessibleScopes[0].Role != model.RoleSuperadmin ||
		pre.AccessibleScopes[0].ArenaID != nil || pre.User.ArenaRoles == nil || len(pre.User.ArenaRoles) != 0 {
		t.Fatalf("expected one global Superadmin scope and an empty arena role list: %v", err)
	}
	tokens, err := cloud.Auth.SelectScope(ctx, model.SelectScopeRequest{
		PreAuthToken: pre.PreAuthToken, ScopeID: pre.AccessibleScopes[0].ScopeID, DeviceID: "role-026-superadmin",
	})
	if err != nil || tokens.ActiveScope == nil || tokens.ActiveScope.Role != model.RoleSuperadmin {
		t.Fatalf("expected the selected Superadmin scope: %v", err)
	}

	participant, err := cloud.Auth.Login(ctx, model.LoginRequest{
		Email: "peserta.1@mock.kicau.test", Password: "KicauMock2026!", DeviceID: "role-026-participant",
	})
	if err != nil || len(participant.AccessibleScopes) != 2 || len(participant.User.ArenaRoles) != 0 {
		t.Fatalf("expected participant and bird owner scopes without an arena: %v", err)
	}
	tokens, err = cloud.Auth.SelectScope(ctx, model.SelectScopeRequest{
		PreAuthToken: participant.PreAuthToken, ScopeID: "global:" + model.RolePesertaLomba, DeviceID: "role-026-participant",
	})
	if err != nil || tokens.ActiveScope == nil || tokens.ActiveScope.Role != model.RolePesertaLomba ||
		tokens.ActiveScope.ArenaID != nil {
		t.Fatalf("expected a global participant scope: %v", err)
	}

	operator, err := cloud.Auth.Login(ctx, model.LoginRequest{
		Email: "operator.a@mock.kicau.test", Password: "KicauMock2026!", DeviceID: "role-026-operator",
	})
	if err != nil || len(operator.AccessibleScopes) != 1 || operator.AccessibleScopes[0].ArenaID == nil ||
		operator.AccessibleScopes[0].Role != model.RoleOperatorMegaApps || len(operator.User.Roles) != 0 {
		t.Fatalf("expected one scoped operator role: %v", err)
	}
	var otherArena string
	if err := db.QueryRow(ctx, "SELECT id::text FROM asset.arenas WHERE id::text <> $1",
		*operator.AccessibleScopes[0].ArenaID).Scan(&otherArena); err != nil {
		t.Fatal(err)
	}
	_, err = cloud.Auth.SelectScope(ctx, model.SelectScopeRequest{
		PreAuthToken: operator.PreAuthToken, DeviceID: "role-026-operator",
		ScopeID: "arena:" + otherArena + ":" + model.RoleOperatorMegaApps,
	})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("expected a different arena to be forbidden: %v", err)
	}
}

func TestRoleConsolidationBootstrap(t *testing.T) {
	ctx, _, cloud := newIntegrationCloud(t)
	const email = "bootstrap@example.test"
	const password = "test-bootstrap-password"
	if err := cloud.User.Bootstrap(ctx, "Admin", email, "081200000026", password); err != nil {
		t.Fatal(err)
	}
	pre, err := cloud.Auth.Login(ctx, model.LoginRequest{
		Email: email, Password: password, DeviceID: "role-026-bootstrap",
	})
	if err != nil || len(pre.AccessibleScopes) != 1 || pre.AccessibleScopes[0].Role != model.RoleAdministratorMegaApps ||
		pre.AccessibleScopes[0].ArenaID != nil {
		t.Fatalf("expected the bootstrap account to sign in as global admin: %v", err)
	}
	if err := cloud.User.Bootstrap(ctx, "Another admin", "second@example.test", "081200000027", password); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("expected a second bootstrap attempt to conflict: %v", err)
	}
}
