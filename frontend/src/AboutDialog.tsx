/**
 * Lignes propres à Excalicloud dans la fenêtre « À propos » de vBlogLib (qui affiche déjà le titre,
 * la version de l'application et celles de vBlogLib).
 */
export function AboutText({ title }: { title: string }) {
  return (
    <>
      {title !== "Excalicloud" && <p className="muted">Excalicloud</p>}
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
    </>
  );
}
