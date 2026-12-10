import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Routes, Route } from 'react-router';
import { vi, describe, it, expect, beforeEach } from 'vitest';
import LandingPage from './LandingPage';
import Login from '../components/Login';
import Signup from '../components/Signup';
import { api } from '../services/apiClient';

describe('LandingPage', () => {
  it('switches interactive preview tabs and sends a demo message', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter initialEntries={['/']}>
        <LandingPage />
      </MemoryRouter>
    );

    expect(screen.getByText(/Online · Disappearing timer 24h/i)).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: /Anonymous/i }));
    expect(screen.getByText(/#late-night-builds/i)).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: /AI Stream/i }));
    expect(screen.getByText(/Built-in Assistant/i)).toBeInTheDocument();

    const input = screen.getByPlaceholderText(/Ask the assistant/i);
    await user.type(input, 'Check preview stream');
    await user.click(screen.getByRole('button', { name: /Send preview message/i }));

    expect(screen.getByText('Check preview stream')).toBeInTheDocument();
  });
});

describe('Login and Signup auth pages', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('renders Login immediately, toggles password visibility, and shows Google button when enabled', async () => {
    const user = userEvent.setup();
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: { recaptchaEnabled: false, googleEnabled: true },
    });

    render(
      <MemoryRouter initialEntries={['/login']}>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/signup" element={<Signup />} />
        </Routes>
      </MemoryRouter>
    );

    const passwordInput = screen.getByLabelText(/^Password$/i);
    expect(passwordInput).toHaveAttribute('type', 'password');

    await user.click(screen.getByRole('button', { name: /Show password/i }));
    expect(passwordInput).toHaveAttribute('type', 'text');

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Continue with Google/i })).toBeInTheDocument();
    });
  });

  it('validates password mismatch on Signup and shows Google button when enabled', async () => {
    const user = userEvent.setup();
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: { recaptchaEnabled: false, googleEnabled: true },
    });

    render(
      <MemoryRouter initialEntries={['/signup']}>
        <Routes>
          <Route path="/signup" element={<Signup />} />
          <Route path="/login" element={<Login />} />
        </Routes>
      </MemoryRouter>
    );

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Continue with Google/i })).toBeInTheDocument();
    });

    await user.type(screen.getByLabelText(/^Email$/i), 'test@example.com');
    await user.type(screen.getByLabelText(/^Username$/i), 'testuser');
    await user.type(screen.getByLabelText(/^Phone number$/i), '1234567890');
    await user.type(screen.getByLabelText(/^Password$/i), 'secret123');
    await user.type(screen.getByLabelText(/^Confirm password$/i), 'different123');

    await user.click(screen.getByRole('button', { name: /Create account/i }));
    expect(screen.getByRole('alert')).toHaveTextContent(/Passwords do not match/i);

    const confirmInput = screen.getByLabelText(/^Confirm password$/i);
    await user.click(screen.getByRole('button', { name: /Show confirm password/i }));
    expect(confirmInput).toHaveAttribute('type', 'text');
  });
});
