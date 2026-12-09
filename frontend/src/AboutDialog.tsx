interface Props {
  /** Titre de l'instance (Paramètres > Apparence). */
  title: string;
  onClose: () => void;
}

/** « À propos » : logiciel, version d'Excalidraw embarquée et licences. */
export function AboutDialog({ title, onClose }: Props) {
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal about-dialog" role="dialog" aria-modal="true" aria-label="À propos" onClick={(e) => e.stopPropagation()}>
        <h3>À propos</h3>
        <p>
          <strong>{title}</strong>
          {title !== "Excalicloud" && <span className="muted"> (Excalicloud)</span>}
        </p>
        <p>Gestionnaire de schémas Excalidraw : arborescence partagée, espace personnel, favoris, historique, liens de partage et accès API / MCP.</p>
        <dl className="about-list">
          <dt>Excalidraw</dt>
          <dd>{__EXCALIDRAW_VERSION__}</dd>
          <dt>Licence</dt>
          <dd>MIT</dd>
        </dl>
        <p className="muted">
          Projet indépendant, ni affilié à Excalidraw ni approuvé par ses auteurs. Composants tiers sous leurs propres licences (Excalidraw, Papicons, polices) : voir THIRD_PARTY_NOTICES.md.
        </p>
        <div className="modal-actions">
          <span className="spacer" />
          <button onClick={onClose} autoFocus>
            Fermer
          </button>
        </div>
      </div>
    </div>
  );
}
