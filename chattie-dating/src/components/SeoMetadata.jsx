import { useEffect } from 'react';
import { useLocation } from 'react-router-dom';

const SITE_URL = 'https://chattie.app';
const indexablePages = {
  '/': {
    title: 'Chattie — Online Dating, Meet People & Chat',
    description: 'Meet people online with Chattie, a dating and social discovery community. Explore profiles, join live chat rooms, and start conversations.',
  },
  '/guides/starting-conversations-online': {
    title: 'How to Start Conversations Online | Chattie',
    description: 'Practical tips for starting respectful online conversations, joining chat rooms, and keeping a connection going through messages.',
  },
};

const privatePageTitles = [
  [/^\/login\/?$/, 'Sign in'],
  [/^\/register\/?$/, 'Create an account'],
  [/^\/forgot-password\/?$/, 'Reset your password'],
  [/^\/onboarding\/?$/, 'Set up your profile'],
];

function setMetaTag(attribute, key, content) {
  let element = document.head.querySelector(`meta[${attribute}="${key}"]`);
  if (!element) {
    element = document.createElement('meta');
    element.setAttribute(attribute, key);
    document.head.appendChild(element);
  }
  element.setAttribute('content', content);
}

export default function SeoMetadata() {
  const { pathname } = useLocation();

  useEffect(() => {
    const normalizedPath = pathname === '/' ? '/' : pathname.replace(/\/+$/, '');
    const page = indexablePages[normalizedPath];
    const isIndexable = Boolean(page);
    const pageTitle = privatePageTitles.find(([pattern]) => pattern.test(pathname))?.[1];
    const title = page?.title || (pageTitle ? `${pageTitle} | Chattie` : 'Chattie');
    const description = page?.description || 'Sign in to your Chattie account to continue.';

    document.title = title;
    setMetaTag('name', 'description', description);
    setMetaTag('name', 'robots', isIndexable ? 'index,follow' : 'noindex,follow');
    setMetaTag('property', 'og:title', title);
    setMetaTag('property', 'og:description', description);
    setMetaTag('property', 'og:url', `${SITE_URL}${normalizedPath}`);
    setMetaTag('property', 'og:type', 'website');
    setMetaTag('property', 'og:image', `${SITE_URL}/og-chattie.png`);
    setMetaTag('property', 'og:image:alt', 'Chattie — meet people online and start a conversation');
    setMetaTag('property', 'og:image:type', 'image/png');
    setMetaTag('property', 'og:image:width', '1200');
    setMetaTag('property', 'og:image:height', '630');
    setMetaTag('name', 'twitter:card', 'summary_large_image');
    setMetaTag('name', 'twitter:title', title);
    setMetaTag('name', 'twitter:description', description);
    setMetaTag('name', 'twitter:image', `${SITE_URL}/og-chattie.png`);
    setMetaTag('name', 'twitter:image:alt', 'Chattie — meet people online and start a conversation');

    let canonical = document.head.querySelector('link[rel="canonical"]');
    if (isIndexable) {
      if (!canonical) {
        canonical = document.createElement('link');
        canonical.rel = 'canonical';
        document.head.appendChild(canonical);
      }
      canonical.href = `${SITE_URL}${normalizedPath}`;
    } else {
      canonical?.remove();
    }
  }, [pathname]);

  return null;
}
