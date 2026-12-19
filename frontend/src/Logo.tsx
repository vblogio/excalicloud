/**
 * Logo par défaut d'Excalicloud (badge rond Gwenn-ha-du, nuage et diagramme), version claire ou sombre
 * selon le thème ; un logo choisi dans Paramètres › Général (me.logo) le remplace.
 */
export const Logo = ({ dark }: { dark?: boolean }) => (
  <img className="vbl-logo" src={dark ? "/logo-dark.svg" : "/favicon.svg"} alt="" />
);
