import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Routes, Route } from 'react-router';
import { vi, describe, it, expect, beforeEach } from 'vitest';
import Login from '../components/Login';
import Signup from '../components/Signup';
import { api } from '../services/apiClient';

describe('Login and Signup auth pages with interactive mascot stage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('reacts to password focus and peek toggle, and shows Google button when enabled', async () => {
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

    expect(screen.getByRole('status')).toHaveTextContent(/Crew is watching the door/i);

    await user.click(screen.getByLabelText(/^Email$/i));
    expect(screen.getByRole('status')).toHaveTextContent(/Following along/i);

    const passwordInput = screen.getByLabelText(/^Password$/i);
    expect(passwordInput).toHaveAttribute('type', 'password');
    await user.click(passwordInput);
    expect(screen.getByRole('status')).toHaveTextContent(/Not looking, promise/i);

    await user.click(screen.getByRole('button', { name: /Show password/i }));
    expect(passwordInput).toHaveAttribute('type', 'text');
    expect(screen.getByRole('status')).toHaveTextContent(/Just a tiny peek/i);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Continue with Google/i })).toBeInTheDocument();
    });
  });

  it('validates password mismatch on Signup, updates mascot mode, and shows Google button', async () => {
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
    expect(screen.getByRole('status')).toHaveTextContent(/Getting your badge ready/i);

    await user.type(screen.getByLabelText(/^Username$/i), 'testuser');
    await user.type(screen.getByLabelText(/^Phone number$/i), '1234567890');

    const passwordInput = screen.getByLabelText(/^Password$/i);
    await user.type(passwordInput, 'secret123');
    expect(screen.getByRole('status')).toHaveTextContent(/Eyes shut tight/i);

    await user.type(screen.getByLabelText(/^Confirm password$/i), 'different123');
    await user.click(screen.getByRole('button', { name: /Create account/i }));

    expect(screen.getByRole('alert')).toHaveTextContent(/Passwords do not match/i);
    expect(screen.getByRole('status')).toHaveTextContent(/Hold on — check those fields/i);

    const confirmInput = screen.getByLabelText(/^Confirm password$/i);
    await user.click(screen.getByRole('button', { name: /Show confirm password/i }));
    expect(confirmInput).toHaveAttribute('type', 'text');
    expect(screen.getByRole('status')).toHaveTextContent(/only one eye open/i);
  });
});
