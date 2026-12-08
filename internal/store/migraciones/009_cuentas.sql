-- Cuentas de usuario con rol y permisos; los perfiles y las sesiones cuelgan de la cuenta.
CREATE TABLE cuenta (
  id INTEGER PRIMARY KEY,
  usuario TEXT NOT NULL UNIQUE COLLATE NOCASE,
  hash TEXT NOT NULL,                       -- bcrypt
  rol TEXT NOT NULL DEFAULT 'usuario' CHECK (rol IN ('admin','usuario')),
  administrar INTEGER NOT NULL DEFAULT 0,
  solicitar INTEGER NOT NULL DEFAULT 1,
  auto_aprobar INTEGER NOT NULL DEFAULT 0,
  activa INTEGER NOT NULL DEFAULT 1,
  creada INTEGER NOT NULL
);
ALTER TABLE profile ADD COLUMN cuenta_id INTEGER REFERENCES cuenta(id) ON DELETE CASCADE;
DELETE FROM auth_session;
ALTER TABLE auth_session ADD COLUMN cuenta_id INTEGER REFERENCES cuenta(id) ON DELETE CASCADE;
ALTER TABLE auth_session ADD COLUMN perfil_id INTEGER REFERENCES profile(id) ON DELETE SET NULL;
