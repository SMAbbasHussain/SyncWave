import { render, screen } from '@testing-library/react';
import App from './App';

test('renders SyncWave login page at root route', () => {
  render(<App />);
  expect(screen.getByText(/SYNCWAVE/i)).toBeInTheDocument();
  expect(screen.getByRole('heading', { name: /Welcome back/i })).toBeInTheDocument();
  expect(screen.getByLabelText(/^Email$/i)).toBeInTheDocument();
  expect(screen.getByLabelText(/^Password$/i)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: /^Sign in$/i })).toBeInTheDocument();
});
