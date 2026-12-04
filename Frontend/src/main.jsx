import { createRoot } from 'react-dom/client';
import HomePage from './other/HomePage.jsx';
import Dashboard from './other/Dashboard.jsx';

const Page = /^\/dashboard\/?$/.test(window.location.pathname) ? Dashboard : HomePage;
createRoot(document.getElementById('root')).render(<Page />);
