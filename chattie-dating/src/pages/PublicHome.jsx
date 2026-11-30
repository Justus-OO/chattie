import { Link } from 'react-router-dom';

const features = [
  {
    number: '01',
    title: 'Discover people',
    description: 'Explore profiles and find people you would like to know better.',
  },
  {
    number: '02',
    title: 'Join a room',
    description: 'Step into live chat rooms and meet people through shared conversations.',
  },
  {
    number: '03',
    title: 'Keep talking',
    description: 'Continue a conversation with direct messages when you connect.',
  },
];

export default function PublicHome() {
  return (
    <main className="seo-home min-h-screen overflow-hidden bg-[#100b17] text-white">
      <header className="mx-auto flex w-full max-w-7xl items-center justify-between px-5 py-5 sm:px-8">
        <Link to="/" className="flex items-center gap-3" aria-label="Chattie home">
          <img src="/favicon.svg" alt="" className="h-9 w-9" />
          <span className="text-xl font-extrabold tracking-tight">Chattie</span>
        </Link>
        <nav aria-label="Main navigation" className="flex items-center gap-3">
          <Link to="/guides/starting-conversations-online" className="hidden rounded-full px-3 py-2 text-sm font-semibold text-white/75 transition hover:text-white sm:inline-flex">
            Conversation guide
          </Link>
          <Link to="/login" className="rounded-full px-4 py-2 text-sm font-semibold text-white/75 transition hover:text-white">
            Sign in
          </Link>
          <Link to="/register" className="rounded-full bg-[#ad2856] px-5 py-2.5 text-sm font-bold text-white transition hover:bg-[#c43b6a] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white">
            Join Chattie
          </Link>
        </nav>
      </header>

      <section className="relative isolate mx-auto flex min-h-[620px] max-w-7xl items-center px-5 py-20 sm:px-8 lg:min-h-[690px]">
        <div aria-hidden="true" className="absolute -right-36 top-14 -z-10 h-[520px] w-[520px] rounded-full bg-fuchsia-700/20 blur-[100px]" />
        <div className="max-w-3xl">
          <p className="mb-6 inline-flex items-center gap-2 rounded-full border border-white/15 bg-white/[0.04] px-4 py-2 text-xs font-bold uppercase tracking-[0.18em] text-fuchsia-200">
            Discover. Connect. Chat.
          </p>
          <h1 className="max-w-3xl text-5xl font-extrabold leading-[1.06] tracking-tight sm:text-6xl lg:text-7xl">
            Meet people online.
            <span className="block bg-gradient-to-r from-fuchsia-300 to-rose-300 bg-clip-text text-transparent">Start a conversation.</span>
          </h1>
          <p className="mt-7 max-w-2xl text-lg leading-8 text-white/70 sm:text-xl">
            Chattie is an online dating and social discovery community. Explore profiles, join live chat rooms, and keep the conversations going with direct messages.
          </p>
          <div className="mt-9 flex flex-wrap gap-4">
            <Link to="/register" className="rounded-full bg-[#ad2856] px-7 py-3.5 text-sm font-bold text-white shadow-lg shadow-fuchsia-950/30 transition hover:bg-[#c43b6a] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white">
              Create your account
            </Link>
            <a href="#how-it-works" className="rounded-full border border-white/20 px-7 py-3.5 text-sm font-bold text-white/85 transition hover:border-white/50 hover:text-white">
              Explore Chattie
            </a>
          </div>
          <p className="mt-5 text-sm text-white/65">
            New to online conversations? <Link to="/guides/starting-conversations-online" className="font-bold text-fuchsia-200 underline decoration-fuchsia-200/50 underline-offset-4 hover:text-white">Read our practical guide</Link>.
          </p>
          <p className="mt-3 text-sm text-white/45">A better conversation can start with a simple hello.</p>
        </div>
      </section>

      <section id="how-it-works" className="border-y border-white/10 bg-white/[0.025]">
        <div className="mx-auto max-w-7xl px-5 py-20 sm:px-8">
          <div className="max-w-2xl">
            <p className="text-xs font-bold uppercase tracking-[0.2em] text-fuchsia-300">How Chattie works</p>
            <h2 className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">Find your way into the conversation.</h2>
            <p className="mt-4 leading-7 text-white/65">Whether you want to browse, talk in a group, or continue one-to-one, Chattie gives you a few simple ways to connect.</p>
          </div>
          <div className="mt-10 grid gap-4 md:grid-cols-3">
            {features.map((feature) => (
              <article key={feature.number} className="rounded-2xl border border-white/10 bg-[#18111f] p-6 sm:p-7">
                <span className="text-sm font-extrabold tracking-widest text-fuchsia-300">{feature.number}</span>
                <h3 className="mt-7 text-xl font-bold">{feature.title}</h3>
                <p className="mt-3 leading-7 text-white/60">{feature.description}</p>
              </article>
            ))}
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-7xl px-5 py-16 sm:px-8">
        <div className="max-w-3xl">
          <p className="text-xs font-bold uppercase tracking-[0.2em] text-fuchsia-300">About Chattie</p>
          <h2 className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">Online dating starts with a good conversation.</h2>
          <p className="mt-5 leading-8 text-white/65">
            Chattie helps you meet people online in a way that feels conversational. Browse profiles to discover people, join live chat rooms for group conversations, and use direct messages to continue a connection. Create an account to explore the community.
          </p>
        </div>
      </section>

      <section aria-labelledby="faq-title" className="border-t border-white/10 bg-white/[0.025]">
        <div className="mx-auto max-w-7xl px-5 py-16 sm:px-8">
          <div className="max-w-3xl">
            <p className="text-xs font-bold uppercase tracking-[0.2em] text-fuchsia-300">Questions</p>
            <h2 id="faq-title" className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">A few things to know before you join.</h2>
            <div className="mt-8 divide-y divide-white/10 border-y border-white/10">
              <details className="py-5">
                <summary className="cursor-pointer text-lg font-bold marker:text-fuchsia-300">What is Chattie?</summary>
                <p className="mt-3 max-w-2xl leading-7 text-white/65">Chattie is an online dating and social discovery community where you can browse profiles, join live chat rooms, and message your connections.</p>
              </details>
              <details className="py-5">
                <summary className="cursor-pointer text-lg font-bold marker:text-fuchsia-300">How do I meet people on Chattie?</summary>
                <p className="mt-3 max-w-2xl leading-7 text-white/65">Create an account, complete your profile, then explore people and chat rooms. When you connect with someone, you can continue the conversation with direct messages.</p>
              </details>
              <details className="py-5">
                <summary className="cursor-pointer text-lg font-bold marker:text-fuchsia-300">Can I join Chattie chat rooms?</summary>
                <p className="mt-3 max-w-2xl leading-7 text-white/65">Yes. After creating an account, browse available rooms and join a live conversation with the community.</p>
              </details>
            </div>
          </div>
        </div>
      </section>

      <section className="mx-auto flex max-w-7xl flex-col gap-7 px-5 py-20 sm:px-8 md:flex-row md:items-center md:justify-between">
        <div>
          <h2 className="text-3xl font-extrabold tracking-tight sm:text-4xl">Your next conversation starts here.</h2>
          <p className="mt-3 max-w-xl leading-7 text-white/65">Create an account to discover profiles, meet people in chat rooms, and message your connections.</p>
        </div>
        <Link to="/register" className="inline-flex shrink-0 items-center justify-center rounded-full bg-white px-7 py-3.5 text-sm font-extrabold text-[#241222] transition hover:bg-fuchsia-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white">
          Get started
        </Link>
      </section>

      <footer className="border-t border-white/10">
        <div className="mx-auto flex max-w-7xl flex-col gap-3 px-5 py-7 text-sm text-white/45 sm:px-8 md:flex-row md:items-center md:justify-between">
          <span>© {new Date().getFullYear()} Chattie</span>
          <nav aria-label="Footer navigation" className="flex gap-5">
            <Link to="/guides/starting-conversations-online" className="transition hover:text-white">Conversation guide</Link>
            <Link to="/login" className="transition hover:text-white">Sign in</Link>
            <Link to="/register" className="transition hover:text-white">Create an account</Link>
          </nav>
        </div>
      </footer>
    </main>
  );
}
