package core

import (
	"path/filepath"
	"strings"
	"testing"
)

// invPluginContentFixture: el plugin a@m (activo) trae skills, comandos y
// agentes; b@m (apagado) trae una skill que no debe aparecer; c@m (activo) no
// trae ninguna de las tres carpetas.
func invPluginContentFixture(t *testing.T) (InventoryRoots, string) {
	t.Helper()
	r := invFixture(t)
	cache := filepath.Join(r.ClaudeSrc, "plugins", "cache")
	a := filepath.Join(cache, "a@m")
	mustWrite(t, filepath.Join(a, "skills", "video", "SKILL.md"), "---\nname: video\n---\nHaz un video.\n")
	mustWrite(t, filepath.Join(a, "skills", "notas", "LEEME.md"), "una carpeta sin SKILL.md no es skill\n")
	mustWrite(t, filepath.Join(a, "commands", "hola.md"), "Saluda.\n")
	mustWrite(t, filepath.Join(a, "commands", "git", "pr.md"), "Abre un PR.\n")
	mustWrite(t, filepath.Join(a, "agents", "revisor.md"), "Revisa.\n")
	mustWrite(t, filepath.Join(cache, "b@m", "skills", "apagada", "SKILL.md"), "no debe salir\n")
	mustWrite(t, filepath.Join(cache, "c@m", "README.md"), "solo un readme\n")
	mustWrite(t, filepath.Join(r.ClaudeSrc, "plugins", "installed_plugins.json"),
		`{"version":2,"plugins":{`+
			`"a@m":[{"scope":"user","installPath":"`+a+`"}],`+
			`"b@m":[{"scope":"user","installPath":"`+filepath.Join(cache, "b@m")+`"}],`+
			`"c@m":[{"scope":"user","installPath":"`+filepath.Join(cache, "c@m")+`"}]}}`)
	mustWrite(t, filepath.Join(r.ClaudeSrc, "settings.json"),
		`{"enabledPlugins": {"a@m": true, "b@m": false, "c@m": true}}`)
	return r, a
}

func invItem(inv Inventory, kind, name string) *InvItem {
	for i := range inv.Items {
		if inv.Items[i].Kind == kind && inv.Items[i].Name == name {
			return &inv.Items[i]
		}
	}
	return nil
}

// Las skills, los comandos y los agentes de un plugin activo aparecen con el
// nombre con que Claude Code los carga («a:video»), en el scope del plugin, de
// solo lectura y con su motivo. Antes el panel no los mostraba.
func TestInventarioListaLoQueTraeUnPlugin(t *testing.T) {
	r, a := invPluginContentFixture(t)
	inv := BuildInventory(r)
	casos := []struct{ kind, name, source string }{
		{"skill", "a:video", filepath.Join(a, "skills", "video", "SKILL.md")},
		{"command", "a:hola", filepath.Join(a, "commands", "hola.md")},
		{"command", "a:git/pr", filepath.Join(a, "commands", "git", "pr.md")},
		{"agent", "a:revisor", filepath.Join(a, "agents", "revisor.md")},
	}
	for _, c := range casos {
		it := invItem(inv, c.kind, c.name)
		if it == nil {
			t.Errorf("falta %s %s", c.kind, c.name)
			continue
		}
		if it.Scope.Level != "plugin" || it.Scope.Name != "a@m" {
			t.Errorf("%s: scope = %+v, quiero el plugin a@m", c.name, it.Scope)
		}
		if it.Editable {
			t.Errorf("%s: lo que trae un plugin no se edita desde ccp", c.name)
		}
		if it.Why != "lo trae el plugin a@m" {
			t.Errorf("%s: why = %q", c.name, it.Why)
		}
		if it.Source != c.source || it.Hash == "" {
			t.Errorf("%s: source/hash = %q / %q", c.name, it.Source, it.Hash)
		}
	}
	for _, it := range inv.Items {
		if strings.HasPrefix(it.Name, "b:") {
			t.Errorf("un plugin apagado no aporta nada: %+v", it)
		}
		if it.Kind == "skill" && strings.HasSuffix(it.Name, ":notas") {
			t.Errorf("una carpeta sin SKILL.md no es skill: %+v", it)
		}
	}
	// Las carpetas que un plugin no trae no dejan sondas «missing».
	for _, p := range inv.Probes {
		if strings.HasPrefix(p.Source, filepath.Join(r.ClaudeSrc, "plugins", "cache", "c@m")) && p.Status == "missing" {
			t.Errorf("sonda de una carpeta que el plugin no trae: %+v", p)
		}
	}
}

// En el panel: la capa global los enseña (como los MCP de plugin) y el perfil
// que tiene el plugin activo los hereda, sin poder editarlos.
func TestConfigItemsEnsenaLasSkillsDeUnPlugin(t *testing.T) {
	r, _ := invPluginContentFixture(t)
	g, err := ConfigItems(r, ConfigLayer{Level: "global"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tipo, name string
	}{{CfgTypeSkills, "a:video"}, {CfgTypeCommands, "a:hola"}, {CfgTypeAgents, "a:revisor"}} {
		it := cfgItemFind(g, c.tipo, c.name)
		if it == nil {
			t.Errorf("la capa global no enseña %s", c.name)
			continue
		}
		if it.Editable || it.Scope.Level != "plugin" {
			t.Errorf("%s: editable=%v scope=%+v", c.name, it.Editable, it.Scope)
		}
	}
	l, err := ConfigItems(r, ConfigLayer{Level: "profile", Name: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if it := cfgItemFind(l, CfgTypeSkills, "a:video"); it == nil || it.Editable {
		t.Errorf("el perfil no hereda la skill del plugin activo (o la deja editable): %+v", it)
	}
}

func TestInvPluginPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"joseiz-studio@joseiz-studio":         "joseiz-studio",
		"superpowers@superpowers-marketplace": "superpowers",
		"sin-marketplace":                     "sin-marketplace",
	} {
		if got := invPluginPrefix(in); got != want {
			t.Errorf("invPluginPrefix(%q) = %q, quiero %q", in, got, want)
		}
	}
}

// Un plugin puede declarar en .claude-plugin/plugin.json otras rutas para sus
// skills, comandos y agentes (como ui-ux-pro-max: "./.claude/skills/"). Se
// suman a las de siempre; una ruta que sale del plugin se ignora.
func TestInventarioRutasPropiasDelManifiesto(t *testing.T) {
	r := invFixture(t)
	d := filepath.Join(r.ClaudeSrc, "plugins", "cache", "d@m")
	mustWrite(t, filepath.Join(d, ".claude-plugin", "plugin.json"),
		`{"name":"d","skills":"./.claude/skills/","commands":["./extra/uno.md","./mas"],"agents":"../fuera"}`)
	mustWrite(t, filepath.Join(d, ".claude", "skills", "diseno", "SKILL.md"), "Diseña.\n")
	mustWrite(t, filepath.Join(d, "skills", "normal", "SKILL.md"), "La de siempre.\n")
	mustWrite(t, filepath.Join(d, "extra", "uno.md"), "Uno.\n")
	mustWrite(t, filepath.Join(d, "mas", "dos.md"), "Dos.\n")
	mustWrite(t, filepath.Join(r.ClaudeSrc, "plugins", "cache", "fuera", "intruso.md"), "No.\n")
	mustWrite(t, filepath.Join(r.ClaudeSrc, "plugins", "installed_plugins.json"),
		`{"version":2,"plugins":{"d@m":[{"scope":"user","installPath":"`+d+`"}]}}`)
	mustWrite(t, filepath.Join(r.ClaudeSrc, "settings.json"), `{"enabledPlugins": {"d@m": true}}`)
	inv := BuildInventory(r)
	for _, c := range []struct{ kind, name string }{
		{"skill", "d:diseno"}, {"skill", "d:normal"}, {"command", "d:uno"}, {"command", "d:dos"},
	} {
		if invItem(inv, c.kind, c.name) == nil {
			t.Errorf("falta %s %s", c.kind, c.name)
		}
	}
	for _, it := range inv.Items {
		if strings.Contains(it.Source, "intruso") {
			t.Errorf("una ruta fuera del plugin no se recorre: %+v", it)
		}
	}
}
