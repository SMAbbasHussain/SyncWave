import React from 'react';
import { Link, useNavigate } from 'react-router';
import {
  FiArrowRight,
  FiCpu,
  FiMessageSquare,
  FiShield,
  FiZap,
} from 'react-icons/fi';
import AmbientBackdrop from '../components/AmbientBackdrop';
import { SyncWaveMark } from '../components/SyncWaveMark';
import LandingPreview from '../components/LandingPreview';
import '../styles/publicSurface.css';
import '../styles/LandingPage.css';

const LandingPage = () => {
  const navigate = useNavigate();

  return (
    <div className="sw-public sw-landing">
      <AmbientBackdrop variant="landing" />

      <header className="sw-nav-wrap">
        <div className="sw-shell sw-nav">
          <Link to="/" className="sw-nav-brand" aria-label="Home">
            <SyncWaveMark showText={true} size={30} />
          </Link>

          <div className="sw-nav-actions">
            <Link to="/login" className="sw-btn sw-btn-ghost sw-btn-sm">
              Sign in
            </Link>
            <Link to="/signup" className="sw-btn sw-btn-primary sw-btn-sm">
              Get started
            </Link>
          </div>
        </div>
      </header>

      <main className="sw-hero">
        <div className="sw-shell sw-hero-grid">
          <div className="sw-hero-copy">
            <h1 className="sw-hero-title sw-hero-stagger sw-stagger-1">
              Real-time messaging{' '}
              <span className="sw-gradient-text">without the baggage.</span>
            </h1>
            <p className="sw-hero-lead sw-hero-stagger sw-stagger-2">
              Direct 1:1 chats, role-managed group channels, privacy-isolated anonymous rooms,
              and a built-in streaming AI assistant — backed by local-first caching for instant loads.
            </p>

            <div className="sw-hero-actions sw-hero-stagger sw-stagger-3">
              <button
                type="button"
                className="sw-btn sw-btn-primary sw-btn-lg"
                onClick={() => navigate('/signup')}
              >
                <span>Sign Up</span>
                <FiArrowRight size={17} aria-hidden="true" />
              </button>
              <button
                type="button"
                className="sw-btn sw-btn-secondary sw-btn-lg"
                onClick={() => navigate('/login')}
              >
                Login
              </button>
            </div>

            <ul
              className="sw-hero-facts sw-hero-stagger sw-stagger-4"
              aria-label="Core capabilities"
            >
              <li>
                <span className="sw-fact-icon" aria-hidden="true">
                  <FiMessageSquare size={14} />
                </span>
                <span>Direct & role-based groups</span>
              </li>
              <li>
                <span className="sw-fact-icon" aria-hidden="true">
                  <FiShield size={14} />
                </span>
                <span>HMAC-isolated anonymous rooms</span>
              </li>
              <li>
                <span className="sw-fact-icon" aria-hidden="true">
                  <FiCpu size={14} />
                </span>
                <span>Streaming SSE AI assistant</span>
              </li>
              <li>
                <span className="sw-fact-icon" aria-hidden="true">
                  <FiZap size={14} />
                </span>
                <span>IndexedDB + ETag sync</span>
              </li>
            </ul>
          </div>

          <div className="sw-hero-visual sw-hero-stagger sw-stagger-2">
            <LandingPreview />
          </div>
        </div>
      </main>
    </div>
  );
};

export default LandingPage;
