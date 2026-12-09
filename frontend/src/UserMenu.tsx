import { useEffect, useState } from "react";
import { ActionMenu } from "./ActionMenu";
import { api, type Me } from "./api";
import { InfoIcon, KeyIcon, LogoutIcon, SettingsIcon, ShareIcon, ShieldIcon } from "./icons";
import type { Tab as SettingsTab } from "./SettingsDialog";

interface Props {
  /** Appelé avant la déconnexion (enregistrement du schéma ouvert). */
  beforeLogout: () => Promise<unknown>;
  /** Ouvre les paramètres sur un onglet. */
  onSettings: (tab: SettingsTab) => void;
  /** Ouvre la fenêtre « À propos ». */
  onAbout: () => void;
}

/**
 * Utilisateur connecté, comme dans Up And Down : bouton avec le cartouche du
 * mode (« oidc » ou « local »), l'identifiant et un bouclier pour un
 * administrateur ; il ouvre un menu (identité, rôle, Paramètres, Jetons d'API,
 * Mes partages, À propos). Le bouton de déconnexion suit (si disponible).
 */
export function UserMenu({ beforeLogout, onSettings, onAbout }: Props) {
  const [me, setMe] = useState<Me | null>(null);
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);

  useEffect(() => {
    api
      .me()
      .then(setMe)
      .catch(() => setMe(null));
  }, []);

  if (!me) return null;
  const oidc = me.mode === "oidc";
  // OIDC : l'identifiant de l'espace personnel (e-mail) ; local : le nom du compte.
  const id = oidc ? me.id : (me.user?.name ?? me.id);
  const who = me.user
    ? me.user.email && me.user.email !== me.user.name
      ? `${me.user.name} (${me.user.email})`
      : me.user.name
    : id;
  const admin = !!me.user?.admin;
  const logout = me.logout;

  return (
    <>
      <button
        className="whoami"
        aria-haspopup="menu"
        aria-expanded={!!anchor}
        title={`Connecté : ${who}${admin ? " (administrateur)" : ""}\nEspace personnel : ${me.id}`}
        onClick={(e) => setAnchor(anchor ? null : e.currentTarget)}
      >
        <span className={`auth-tag ${oidc ? "oidc" : "local"}`}>{oidc ? "oidc" : "local"}</span>
        <span className="user-id">{id}</span>
        {admin && (
          <span className="admin-shield" aria-label="Administrateur">
            <ShieldIcon size={14} />
          </span>
        )}
      </button>
      {anchor && (
        <ActionMenu anchor={anchor} onClose={() => setAnchor(null)}>
          <div className="menu-head">
            <strong>{me.user?.name ?? id}</strong>
            <small className="muted">{me.user?.email || me.id}</small>
            {admin && <small className="muted">Administrateur</small>}
          </div>
          <hr />
          <button role="menuitem" onClick={() => onSettings("apparence")}>
            <SettingsIcon />
            Paramètres
          </button>
          <button role="menuitem" onClick={() => onSettings("api")}>
            <KeyIcon />
            Jetons d'API
          </button>
          <button role="menuitem" onClick={() => onSettings("partage")}>
            <ShareIcon />
            Mes partages
          </button>
          <hr />
          <button role="menuitem" onClick={onAbout}>
            <InfoIcon />
            À propos
          </button>
        </ActionMenu>
      )}
      {logout && (
        <button
          className="icon-btn"
          aria-label={`Se déconnecter (${who})`}
          title={`Connecté : ${who}\nCliquer pour se déconnecter`}
          onClick={() => beforeLogout().finally(() => location.assign(logout))}
        >
          <LogoutIcon />
        </button>
      )}
    </>
  );
}
