package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/HugehardJiang/buugoo/internal/ledger"
)

func (s *server) routeLedger(priv *echo.Group) {
	priv.GET("/ledger/overview", s.ledgerOverview)
	priv.POST("/ledger/batches", s.ledgerCreateBatch)
	priv.POST("/ledger/groups/:id/split", s.ledgerSplitGroup)
	priv.PUT("/ledger/entries/:id", s.ledgerUpdateEntry)
	priv.DELETE("/ledger/entries/:id", s.ledgerDeleteEntry)
	priv.DELETE("/ledger/groups/:id", s.ledgerDeleteGroup)
	priv.POST("/ledger/restore", s.ledgerRestore)
	priv.PUT("/ledger/budgets", s.ledgerUpsertBudget)
	priv.DELETE("/ledger/budgets/:id", s.ledgerDeleteBudget)
	priv.POST("/ledger/categories", s.ledgerCreateCategory)
	priv.DELETE("/ledger/categories/:id", s.ledgerDeleteCategory)
	priv.GET("/ledger/export", s.ledgerExport)
}

func (s *server) ledgerOverview(c echo.Context) error {
	q := ledger.OverviewQuery{
		StartDate:    c.QueryParam("start_date"),
		EndDate:      c.QueryParam("end_date"),
		ExcludeLarge: c.QueryParam("exclude_large") == "1" || c.QueryParam("exclude_large") == "true",
		Mode:         c.QueryParam("mode"),
	}
	res, err := s.Ledger.Overview(c.Request().Context(), currentUser(c).ID, q, time.Now())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

func (s *server) ledgerCreateBatch(c echo.Context) error {
	var req ledger.BatchInput
	if err := bind(c, &req); err != nil {
		return err
	}
	res, err := s.Ledger.CreateBatch(c.Request().Context(), currentUser(c).ID, req, time.Now())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

func (s *server) ledgerSplitGroup(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var req ledger.ItemInput
	if err := bind(c, &req); err != nil {
		return err
	}
	res, err := s.Ledger.SplitGroupRemainder(c.Request().Context(), currentUser(c).ID, id, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

func (s *server) ledgerUpdateEntry(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var req ledger.EntryPatch
	if err := bind(c, &req); err != nil {
		return err
	}
	ent, err := s.Ledger.UpdateEntry(c.Request().Context(), currentUser(c).ID, id, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ent)
}

func (s *server) ledgerDeleteEntry(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	snap, err := s.Ledger.DeleteEntry(c.Request().Context(), currentUser(c).ID, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, snap)
}

func (s *server) ledgerDeleteGroup(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	snap, err := s.Ledger.DeleteGroup(c.Request().Context(), currentUser(c).ID, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, snap)
}

func (s *server) ledgerRestore(c echo.Context) error {
	var req ledger.DeleteSnapshot
	if err := bind(c, &req); err != nil {
		return err
	}
	if err := s.Ledger.Restore(c.Request().Context(), currentUser(c).ID, req); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (s *server) ledgerUpsertBudget(c echo.Context) error {
	var req struct {
		Month      string `json:"month"`
		Category   string `json:"category"`
		LimitCents int64  `json:"limit_cents"`
	}
	if err := bind(c, &req); err != nil {
		return err
	}
	b, err := s.Ledger.UpsertBudget(c.Request().Context(), currentUser(c).ID, req.Month, req.Category, req.LimitCents)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, b)
}

func (s *server) ledgerDeleteBudget(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := s.Ledger.DeleteBudget(c.Request().Context(), currentUser(c).ID, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (s *server) ledgerCreateCategory(c echo.Context) error {
	var req struct {
		Direction string `json:"direction"`
		Name      string `json:"name"`
		Color     string `json:"color"`
	}
	if err := bind(c, &req); err != nil {
		return err
	}
	cat, err := s.Ledger.CreateCategory(c.Request().Context(), currentUser(c).ID, req.Direction, req.Name, req.Color)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cat)
}

func (s *server) ledgerDeleteCategory(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := s.Ledger.DeleteCategory(c.Request().Context(), currentUser(c).ID, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (s *server) ledgerExport(c echo.Context) error {
	format := strings.TrimSpace(strings.ToLower(c.QueryParam("format")))
	startDate := c.QueryParam("start_date")
	endDate := c.QueryParam("end_date")
	ctx, uid, now := c.Request().Context(), currentUser(c).ID, time.Now()
	if format == "json" {
		data, sStr, eStr, err := s.Ledger.ExportJSON(ctx, uid, startDate, endDate, now)
		if err != nil {
			return err
		}
		c.Response().Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="buugoo-ledger-%s-%s.json"`, sStr, eStr))
		return c.Blob(http.StatusOK, "application/json; charset=utf-8", data)
	}
	data, sStr, eStr, err := s.Ledger.ExportCSV(ctx, uid, startDate, endDate, now)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="buugoo-ledger-%s-%s.csv"`, sStr, eStr))
	return c.Blob(http.StatusOK, "text/csv; charset=utf-8", data)
}
