import { Link } from 'react-router-dom';

const guideUrl = 'https://chattie.app/guides/starting-conversations-online';
const headline = 'How to Start a Conversation Online: 7 Practical Tips';
const description = 'Practical tips for starting respectful online conversations, joining chat rooms, and keeping a connection going through messages.';

const articleSchema = {
  '@context': 'https://schema.org',
  '@type': 'Article',
  headline,
  description,
  mainEntityOfPage: guideUrl,
  author: {
    '@type': 'Organization',
    name: 'Chattie',
    url: 'https://chattie.app/',
  },
  publisher: {
    '@type': 'Organization',
    name: 'Chattie',
    url: 'https://chattie.app/',
  },
};

const tips = [
  {
    title: 'Start with something specific',
    body: 'If you are responding to a profile, mention one detail that genuinely caught your attention. A specific observation gives the other person something easy to respond to and feels more personal than a copied greeting.',
  },
  {
    title: 'Ask an open, low-pressure question',
    body: 'Choose a question that invites a short story or opinion, rather than a yes-or-no answer. Keep it relevant to what the person has shared, and let the conversation develop naturally instead of sending several questions at once.',
  },
  {
    title: 'Share a little about yourself too',
    body: 'Good conversations go both ways. Add a related thought or small detail about yourself so the exchange does not feel like an interview. You do not need to share private information to be warm or interesting.',
  },
  {
    title: 'Use group chat to find a shared topic',
    body: 'A live chat room can make it easier to join a conversation around a common subject. Listen first, follow the room discussion, and contribute in a way that leaves space for other people to take part.',
  },
  {
    title: 'Move to direct messages when it feels mutual',
    body: 'If you both seem interested in continuing, use direct messages when they are available. Be clear, friendly, and respectful of the other person’s pace. No reply is also a boundary; avoid repeated messages if someone does not respond.',
  },
  {
    title: 'Respect differences and boundaries',
    body: 'People have different communication styles and may be looking for different kinds of connections. Be honest about your intentions, accept a no gracefully, and do not pressure anyone to share more than they want to.',
  },
  {
    title: 'Keep personal safety in mind',
    body: 'Take time to build trust. Avoid sharing passwords, financial details, or sensitive personal information with someone you just met. If you choose to meet offline, tell someone you trust and choose a public place. Use available report or block tools if an interaction makes you uncomfortable.',
  },
];

export default function ConversationGuide() {
  return (
    <main className="seo-home min-h-screen bg-[#100b17] text-white">
      <script type="application/ld+json">{JSON.stringify(articleSchema)}</script>
      <header className="mx-auto flex w-full max-w-5xl items-center justify-between px-5 py-5 sm:px-8">
        <Link to="/" className="flex items-center gap-3" aria-label="Chattie home">
          <img src="/favicon.svg" alt="" className="h-9 w-9" />
          <span className="text-xl font-extrabold tracking-tight">Chattie</span>
        </Link>
        <Link to="/register" className="rounded-full bg-[#ad2856] px-5 py-2.5 text-sm font-bold text-white transition hover:bg-[#c43b6a] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white">
          Join Chattie
        </Link>
      </header>

      <article className="mx-auto max-w-3xl px-5 pb-20 pt-10 sm:px-8 sm:pt-16">
        <nav aria-label="Breadcrumb" className="mb-8 text-sm text-white/65">
          <Link to="/" className="underline decoration-white/30 underline-offset-4 hover:text-white">Home</Link>
          <span aria-hidden="true" className="px-2">/</span>
          <span>Conversation guide</span>
        </nav>

        <header>
          <p className="text-xs font-bold uppercase tracking-[0.2em] text-fuchsia-300">Chattie conversation guide</p>
          <h1 className="mt-4 text-4xl font-extrabold leading-tight tracking-tight sm:text-5xl">{headline}</h1>
          <p className="mt-6 text-lg leading-8 text-white/70">{description}</p>
        </header>

        <div className="mt-10 border-y border-white/10 py-6 leading-8 text-white/75">
          Starting a conversation with someone new can feel awkward. A thoughtful opener, genuine curiosity, and respect for boundaries can make online dating and social discovery feel more natural. Use these ideas in profile discovery, live chat rooms, or direct messages.
        </div>

        <div className="mt-8 space-y-8">
          {tips.map((tip, index) => (
            <section key={tip.title} aria-labelledby={`conversation-tip-${index + 1}`}>
              <h2 id={`conversation-tip-${index + 1}`} className="text-xl font-bold sm:text-2xl">
                <span className="mr-3 text-sm font-extrabold tracking-widest text-fuchsia-300">{String(index + 1).padStart(2, '0')}</span>
                {tip.title}
              </h2>
              <p className="mt-3 leading-8 text-white/70">{tip.body}</p>
            </section>
          ))}
        </div>

        <section className="mt-12 rounded-2xl border border-white/10 bg-white/[0.04] p-6 sm:p-8">
          <h2 className="text-2xl font-extrabold">Ready to meet people and start a conversation?</h2>
          <p className="mt-3 leading-7 text-white/70">Explore profiles, join a live room, or continue a connection with direct messages on Chattie.</p>
          <Link to="/register" className="mt-6 inline-flex rounded-full bg-[#ad2856] px-6 py-3 text-sm font-bold text-white transition hover:bg-[#c43b6a] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white">
            Create your account
          </Link>
        </section>
      </article>

      <footer className="border-t border-white/10">
        <div className="mx-auto flex max-w-5xl flex-col gap-3 px-5 py-7 text-sm text-white/65 sm:px-8 md:flex-row md:items-center md:justify-between">
          <span>© {new Date().getFullYear()} Chattie</span>
          <Link to="/" className="transition hover:text-white">Back to Chattie home</Link>
        </div>
      </footer>
    </main>
  );
}
