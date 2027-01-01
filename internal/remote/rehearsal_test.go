package remote

import (
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestTablesIn(t *testing.T) {
	long := strings.Repeat("x", 200000)
	for _, c := range []struct {
		engine, dump string
		want         int64
	}{
		{model.EnginePostgres, "CREATE TABLE public.a (\n x int\n);\nCOPY public.a (x) FROM stdin;\nCREATE TABLE no\n" + long + "\n\\.\nCREATE UNLOGGED TABLE b (\nCREATE TABLESPACE no\n", 2},
		{model.EnginePostgres, "COPY a (x) FROM stdin;\r\n\\.\r\nCREATE TABLE \"B\" (", 1},
		{model.EngineMySQL, "CREATE TABLE `a` (\nINSERT INTO `a` VALUES ('" + long + "CREATE TABLE `no`');\n/*!50001 CREATE VIEW `v`*/;\nCREATE TABLE IF NOT EXISTS `general_log` (\nCREATE TABLE `b` (\n", 2},
		{model.EngineMySQL, "", 0},
	} {
		if n, e := tablesIn(c.engine, strings.NewReader(c.dump)); e != nil || n != c.want {
			t.Errorf("%.40q: %d, want %d %v", c.dump, n, c.want, e)
		}
	}
}

func TestRehearsalsStayApart(t *testing.T) {
	for engine, r := range rehearsals {
		r.run = strings.ReplaceAll(r.run, "command -v ", "")
		if strings.Contains(r.run, "-v ") || strings.Contains(r.run, "-p ") {
			t.Error(engine, "reaches outside its container")
		}
	}
}
