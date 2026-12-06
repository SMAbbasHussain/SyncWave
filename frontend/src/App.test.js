import { render, screen } from '@testing-library/react';
import App from './App';

test('renders SyncWave landing page', () => {
  render(<App />);
  expect(screen.getByText(/SYNCWAVE/i)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: /Login/i })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: /Sign Up/i })).toBeInTheDocument();
});
