import { Link, useInRouterContext, useLocation } from 'react-router-dom';

const TABS = [['/seeds', 'Seeding'], ['/conflicts', 'Conflicts']];

/** Switches between Setup's pages: nothing where a page is shown on its own, without the app. */
export function SetupTabs() {
  return useInRouterContext() ? <Tabs /> : null;
}

function Tabs() {
  const { pathname } = useLocation();
  return (
    <nav className="filter-chips setup-tabs" aria-label="Setup">
      {TABS.map(([path, label]) => (
        <Link key={path} to={path} aria-current={pathname === path ? 'page' : undefined}>{label}</Link>
      ))}
    </nav>
  );
}
