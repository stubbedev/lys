pkgs: {
  # at-spi2-core's bus launcher and registry daemon live in libexec, off PATH;
  # atspitest runs them.
  ATSPI_LIBEXEC = "${pkgs.at-spi2-core}/libexec";
  # The launcher keeps the accessibility switch in GSettings
  # (org.gnome.desktop.interface), so atspitest hands it the schema.
  ATSPI_GSETTINGS_SCHEMA_DIR = pkgs.glib.getSchemaPath pkgs.gsettings-desktop-schemas;
}
