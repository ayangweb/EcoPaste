package main

// NSGo reads this catalog for the app name and installer languages; the
// app's own text comes from internal/i18n. Importing it registers the
// languages with NSGo so the Windows installer can localize its UI.
import _ "github.com/ayangweb/EcoPaste/cmd/ecopaste/locales"
