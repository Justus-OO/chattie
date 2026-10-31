import { Link } from 'react-router-dom';
import ChattieBrand from '../components/ChattieBrand';
import './PublicHome.css';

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
    <main className="public-home min-h-screen overflow-hidden">
      <header className="public-home__header mx-auto flex w-full max-w-7xl items-center justify-between px-5 py-5 sm:px-8">
        <Link to="/" className="flex items-center gap-3" aria-label="Chattie home">
          <ChattieBrand showName />
        </Link>
        <nav aria-label="Main navigation" className="flex items-center gap-1 sm:gap-3">
          <Link to="/guides/starting-conversations-online" className="public-home__text-link hidden px-3 py-2 text-sm font-semibold sm:inline-flex">
            Conversation guide
          </Link>
          <Link to="/login" className="public-home__text-link whitespace-nowrap px-2 py-3 text-sm font-semibold sm:px-4">
            Sign in
          </Link>
          <Link to="/register" className="public-home__button public-home__button--primary whitespace-nowrap px-3 py-3.5 text-xs sm:px-5 sm:py-2.5 sm:text-sm">
            Join Chattie
          </Link>
        </nav>
      </header>

      <section className="relative isolate mx-auto flex min-h-[560px] max-w-7xl items-center px-5 py-20 sm:px-8 lg:min-h-[650px]">
        <div aria-hidden="true" className="pointer-events-none absolute -right-32 top-12 -z-10 h-[440px] w-[440px] border border-[color:var(--border)] bg-[color:var(--accent-soft)]" />
        <div className="w-full min-w-0 max-w-3xl">
          <p className="public-home__eyebrow mb-6 inline-flex items-center border border-[color:var(--border)] bg-[color:var(--surface)] px-4 py-2">
            Discover. Connect. Chat.
          </p>
          <h1 className="max-w-3xl text-4xl font-extrabold leading-[1.06] tracking-tight sm:text-6xl lg:text-7xl">
            Meet people online.
            <span className="public-home__title-accent block">Start a conversation.</span>
          </h1>
          <p className="public-home__muted mt-7 max-w-2xl text-lg leading-8 sm:text-xl">
            Chattie is an online dating and social discovery community. Explore profiles, join live chat rooms, and keep the conversations going with direct messages.
          </p>
          <div className="mt-9 flex flex-wrap gap-4">
            <Link to="/register" className="public-home__button public-home__button--primary px-7 py-3.5 text-sm">
              Create your account
            </Link>
            <a href="#how-it-works" className="public-home__button public-home__button--secondary px-7 py-3.5 text-sm">
              Explore Chattie
            </a>
          </div>
          <p className="public-home__muted mt-5 text-sm">
            New to online conversations? <Link to="/guides/starting-conversations-online" className="public-home__accent-link">Read our practical guide</Link>.
          </p>
          <p className="public-home__subtle mt-3 text-sm">A better conversation can start with a simple hello.</p>
        </div>
      </section>

      <section id="how-it-works" className="public-home__band">
        <div className="mx-auto max-w-7xl px-5 py-20 sm:px-8">
          <div className="max-w-2xl">
            <p className="public-home__eyebrow">How Chattie works</p>
            <h2 className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">Find your way into the conversation.</h2>
            <p className="public-home__muted mt-4 leading-7">Whether you want to browse, talk in a group, or continue one-to-one, Chattie gives you a few simple ways to connect.</p>
          </div>
          <div className="mt-10 grid gap-4 md:grid-cols-3">
            {features.map((feature) => (
              <article key={feature.number} className="public-home__card p-6 sm:p-7">
                <span className="public-home__eyebrow">{feature.number}</span>
                <h3 className="mt-7 text-xl font-bold">{feature.title}</h3>
                <p className="public-home__muted mt-3 leading-7">{feature.description}</p>
              </article>
            ))}
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-7xl px-5 py-16 sm:px-8">
        <div className="max-w-3xl">
          <p className="public-home__eyebrow">About Chattie</p>
          <h2 className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">Online dating starts with a good conversation.</h2>
          <p className="public-home__muted mt-5 leading-8">
            Chattie helps you meet people online in a way that feels conversational. Browse profiles to discover people, join live chat rooms for group conversations, and use direct messages to continue a connection. Create an account to explore the community.
          </p>
        </div>
      </section>

      <section aria-labelledby="faq-title" className="public-home__band">
        <div className="mx-auto max-w-7xl px-5 py-16 sm:px-8">
          <div className="max-w-3xl">
            <p className="public-home__eyebrow">Questions</p>
            <h2 id="faq-title" className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">A few things to know before you join.</h2>
            <div className="public-home__faq mt-8">
              <details className="py-5">
                <summary className="text-lg">What is Chattie?</summary>
                <p className="public-home__muted mt-3 max-w-2xl leading-7">Chattie is an online dating and social discovery community where you can browse profiles, join live chat rooms, and message your connections.</p>
              </details>
              <details className="py-5">
                <summary className="text-lg">How do I meet people on Chattie?</summary>
                <p className="public-home__muted mt-3 max-w-2xl leading-7">Create an account, complete your profile, then explore people and chat rooms. When you connect with someone, you can continue the conversation with direct messages.</p>
              </details>
              <details className="py-5">
                <summary className="text-lg">Can I join Chattie chat rooms?</summary>
                <p className="public-home__muted mt-3 max-w-2xl leading-7">Yes. After creating an account, browse available rooms and join a live conversation with the community.</p>
              </details>
            </div>
          </div>
        </div>
      </section>

      <section className="mx-auto flex max-w-7xl flex-col gap-7 px-5 py-20 sm:px-8 md:flex-row md:items-center md:justify-between">
        <div>
          <h2 className="text-3xl font-extrabold tracking-tight sm:text-4xl">Your next conversation starts here.</h2>
          <p className="public-home__muted mt-3 max-w-xl leading-7">Create an account to discover profiles, meet people in chat rooms, and message your connections.</p>
        </div>
        <Link to="/register" className="public-home__button public-home__button--primary shrink-0 px-7 py-3.5 text-sm">
          Get started
        </Link>
      </section>

      <footer className="public-home__footer">
        <div className="public-home__subtle mx-auto flex max-w-7xl flex-col gap-3 px-5 py-7 text-sm sm:px-8 md:flex-row md:items-center md:justify-between">
          <span>© {new Date().getFullYear()} Chattie</span>
          <nav aria-label="Footer navigation" className="flex gap-5">
            <Link to="/guides/starting-conversations-online" className="public-home__text-link">Conversation guide</Link>
            <Link to="/login" className="public-home__text-link">Sign in</Link>
            <Link to="/register" className="public-home__text-link">Create an account</Link>
          </nav>
        </div>
      </footer>
    </main>
  );
}
