// Réglages propres à Excalicloud, dans la modale de paramètres de vBlogLib :
// tri par défaut (dans l'onglet Général), onglets Excalidraw, Poubelle et Liens de partage.
// Titre, logo, compte, jetons, utilisateurs et intégration : onglets standard (standardTabs).
import { useEffect, useState } from "react";
import { ConfirmDialog, CopyIcon, copyText, ShareIcon, TrashIcon, UpdateIcon, type SettingsTab } from "@vbloglib/ui";
import { api, type Channel, type Settings, type Share, type Sort, type UpdateStatus } from "./api";
import { fmtExpiry } from "./ShareDialog";
import { INSTALLED, pendingVersion, rebuildCommand } from "./update";

const CHANNELS: { id: Channel; label: string; hint: string }[] = [
  { id: "latest", label: "Stable", hint: "latest : versions publiées officiellement (recommandé)." },
  {
    id: "next",
    label: "Préversion",
    hint: "next : construite à chaque modification de la branche principale d'Excalidraw. Nouveautés en avance, stabilité non garantie. Son numéro (0.18.0-<commit>) est inférieur à la dernière stable alors que le code est plus récent.",
  },
];

/** Tris proposés pour la liste des schémas (les dossiers restent en tête). */
const SORTS: { id: Sort; label: string }[] = [
  { id: "name", label: "Par nom" },
  { id: "modified", label: "Par date de modification" },
  { id: "size", label: "Par taille" },
];

/** Délais de purge de la poubelle (0 : jamais). */
const TRASH_DAYS = [
  { days: 0, label: "Jamais" },
  { days: 1, label: "1 jour" },
  { days: 7, label: "7 jours" },
  { days: 30, label: "30 jours" },
];

interface SettingsProps {
  settings: Settings;
  onChange: (s: Settings) => void;
}

const errText = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** Applique un réglage ; le bandeau d'erreur de la modale signale un échec. */
function useApply({ onChange }: SettingsProps, onError: (m: string | null) => void) {
  const [busy, setBusy] = useState(false);
  const apply = async (op: () => Promise<Settings>) => {
    setBusy(true);
    onError(null);
    try {
      onChange(await op());
    } catch (e) {
      onError(errText(e));
    } finally {
      setBusy(false);
    }
  };
  return { busy, apply };
}

function Radio<T extends string | number>(p: {
  label: string;
  items: { id: T; label: string; hint?: string; extra?: string }[];
  value: T;
  busy: boolean;
  onPick: (v: T) => void;
}) {
  return (
    <div className="radio-group" role="radiogroup" aria-label={p.label}>
      {p.items.map((c) => (
        <button
          key={String(c.id)}
          type="button"
          role="radio"
          aria-checked={p.value === c.id}
          className={p.value === c.id ? "on" : ""}
          disabled={p.busy}
          title={c.hint}
          onClick={() => p.value !== c.id && p.onPick(c.id)}
        >
          {c.label}
          {c.extra !== undefined && <small>{c.extra}</small>}
        </button>
      ))}
    </div>
  );
}

/** Tri par défaut de l'explorateur : affiché dans l'onglet Général. */
export function SortField(p: SettingsProps & { onError: (m: string | null) => void }) {
  const { busy, apply } = useApply(p, p.onError);
  return (
    <div className="field app-field">
      <h4>Tri par défaut</h4>
      <Radio label="Tri par défaut de la liste" items={SORTS} value={p.settings.sort} busy={busy} onPick={(s) => apply(() => api.setSort(s))} />
      <small className="muted">
        Ordre de l'explorateur et de la Galerie à l'ouverture, pour tous les utilisateurs. Les dossiers restent en tête ; le
        menu Trier change l'ordre pour la session.
      </small>
    </div>
  );
}

function ExcalidrawTab(p: SettingsProps & { update: UpdateStatus | null; onError: (m: string | null) => void }) {
  const { busy, apply } = useApply(p, p.onError);
  const [copied, setCopied] = useState(false);
  const pending = pendingVersion(p.update, p.settings.channel);
  const cmd = pending ? rebuildCommand(pending) : null;
  const copy = () =>
    cmd &&
    copyText(cmd).then((ok) => {
      if (!ok) return;
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  return (
    <div className="field app-field">
      <h4>Version à suivre</h4>
      <Radio
        label="Canal d'Excalidraw"
        items={CHANNELS.map((c) => ({ ...c, extra: p.update?.tags?.[c.id] ?? "?" }))}
        value={p.settings.channel}
        busy={busy}
        onPick={(c) => apply(() => api.setChannel(c))}
      />
      <small className="muted">{CHANNELS.find((c) => c.id === p.settings.channel)?.hint}</small>
      <p className="versions">
        Version installée : <b>{INSTALLED}</b>
        <br />
        {!p.update?.enabled ? (
          "Vérification des mises à jour désactivée (UPDATE_CHECK=false)."
        ) : !p.update.tags && !p.update.latest ? (
          "Registre npm injoignable pour l'instant : versions publiées inconnues."
        ) : pending ? (
          <>
            À installer : <b>{pending}</b>
          </>
        ) : (
          "À jour pour ce canal."
        )}
      </p>
      {cmd && (
        <>
          <small className="muted">
            Excalidraw est compilé dans l'image : changer de canal ou de version ne prend effet qu'après reconstruction,
            depuis le dossier du docker-compose :
          </small>
          <div className="cmd">
            <code>{cmd}</code>
            <button type="button" className="vbl-icon-btn" onClick={copy} title="Copier" aria-label="Copier la commande">
              <CopyIcon />
            </button>
          </div>
          <small className="muted">
            {copied ? (
              "Commande copiée."
            ) : (
              <>
                Pour conserver ce choix aux reconstructions suivantes, mettre <code>EXCALIDRAW_VERSION={pending}</code> dans{" "}
                <code>.env</code>. Tester l'image avant la mise en service : les versions 0.x peuvent changer d'API.
              </>
            )}
          </small>
        </>
      )}
      <a className="link" href="https://github.com/excalidraw/excalidraw/releases" target="_blank" rel="noreferrer">
        Notes de version
      </a>
    </div>
  );
}

function TrashTab(p: SettingsProps & { onError: (m: string | null) => void }) {
  const { busy, apply } = useApply(p, p.onError);
  const days = p.settings.trashDays;
  return (
    <div className="field app-field">
      <h4>Suppression définitive automatique</h4>
      <Radio
        label="Purge de la poubelle"
        items={TRASH_DAYS.map((d) => ({ id: d.days, label: d.label }))}
        value={days}
        busy={busy}
        onPick={(d) => apply(() => api.setTrashDays(d))}
      />
      <small className="muted">
        {days
          ? `Les éléments mis à la poubelle sont supprimés définitivement ${days} jour${days > 1 ? "s" : ""} après leur suppression.`
          : "La poubelle garde tout jusqu'à ce qu'on la vide ; son icône indique si elle contient des éléments."}
      </small>
    </div>
  );
}

function SharesTab({ admin, onError }: { admin: boolean; onError: (m: string | null) => void }) {
  const [shares, setShares] = useState<Share[] | null>(null);
  const [ask, setAsk] = useState<{ message: string; op: () => Promise<void> } | null>(null);
  const load = () =>
    api
      .shares()
      .then(setShares)
      .catch((e) => onError(errText(e)));
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const run = async (op: () => Promise<void>) => {
    onError(null);
    try {
      await op();
    } catch (e) {
      onError(errText(e));
    }
    load();
  };
  return (
    <div className="field app-field">
      <h4>Liens actifs</h4>
      {shares?.length ? (
        <ul className="share-list all">
          {shares.map((s) => (
            <li key={s.id}>
              <div className="cmd">
                <code title={api.shareUrl(s.token)}>{s.path}</code>
                <button
                  type="button"
                  className="vbl-icon-btn danger"
                  onClick={() => setAsk({ message: `Révoquer le lien vers « ${s.path} » ?`, op: () => api.revokeShare(s.id) })}
                  title="Révoquer"
                  aria-label={`Révoquer le lien vers ${s.path}`}
                >
                  <TrashIcon />
                </button>
              </div>
              <small className="muted">
                Créé le {new Date(s.created).toLocaleDateString(undefined, { dateStyle: "short" })} · {fmtExpiry(s)}
              </small>
            </li>
          ))}
        </ul>
      ) : (
        <small className="muted">
          {shares
            ? "Aucun lien actif. Pour partager un schéma en lecture seule : icône de partage de la barre du haut, ou menu « … » de l'explorateur."
            : "Chargement…"}
        </small>
      )}
      {admin && !!shares?.length && (
        <button
          type="button"
          className="vbl-btn danger"
          style={{ alignSelf: "flex-start" }}
          onClick={() =>
            setAsk({
              message:
                "Révoquer tous les liens de partage ? La clé de signature est renouvelée : aucun lien existant ne fonctionnera plus.",
              op: api.revokeAllShares,
            })
          }
        >
          Tout révoquer
        </button>
      )}
      {ask && (
        <ConfirmDialog
          title="Liens de partage"
          confirm="Révoquer"
          danger
          onConfirm={() => {
            const op = ask.op;
            setAsk(null);
            run(op);
          }}
          onClose={() => setAsk(null)}
        >
          {ask.message}
        </ConfirmDialog>
      )}
    </div>
  );
}

/** Onglets d'Excalicloud, à la suite des onglets standard. Réglages partagés : administrateurs. */
export function appTabs(p: SettingsProps & { admin: boolean; update: UpdateStatus | null }): SettingsTab[] {
  const pending = pendingVersion(p.update, p.settings.channel);
  return [
    {
      id: "excalidraw",
      label: "Excalidraw",
      icon: <UpdateIcon />,
      visible: p.admin,
      badge: pending ? 1 : undefined,
      render: ({ onError }) => <ExcalidrawTab {...p} onError={onError} />,
    },
    { id: "trash", label: "Poubelle", icon: <TrashIcon />, visible: p.admin, render: ({ onError }) => <TrashTab {...p} onError={onError} /> },
    { id: "shares", label: "Liens de partage", icon: <ShareIcon />, render: ({ onError }) => <SharesTab admin={p.admin} onError={onError} /> },
  ];
}
