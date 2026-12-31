import { Routes, Route, Navigate } from 'react-router-dom';
import Attendees from './components/Attendees';
import Seeds from './components/Seeds';
import Conflicts from './components/Conflicts';
import Results from './components/Results';
import { Report } from './components/report/Report';
import { Stream } from './components/stream/Stream';
import { Login } from './components/Login';
import { NavBar } from './components/NavBar';
import { NotificationHub } from './components/common/NotificationHub';
import { NavSlotsProvider } from './components/common/NavSlots';
import { DrinkWheel } from './components/wheel/DrinkWheel';

function App() {
  return (
    <Routes>
      <Route path="/wheel" element={<DrinkWheel />} />
      <Route path="*" element={
        <NavSlotsProvider>
          <NavBar />
          <Routes>
            <Route path="/" element={<Navigate to="/report" replace />} />
            <Route path="/attendees" element={<Attendees />} />
            <Route path="/seeds" element={<Seeds />} />
            <Route path="/conflicts" element={<Conflicts />} />
            <Route path="/report" element={<Report />} />
            <Route path="/stream" element={<Stream />} />
            <Route path="/results" element={<Results />} />
            <Route path="/login" element={<Login />} />
          </Routes>
          <NotificationHub />
        </NavSlotsProvider>
      } />
    </Routes>
  );
}

export default App;
