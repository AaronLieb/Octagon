import React, { useState, useEffect } from 'react';
import { useTournament } from '../utils/tournament';
import { api, errorMessage } from '../utils/api';
import { DataTable } from './common/DataTable';
import { LoadingSpinner, ErrorMessage } from './common/LoadingError';
import { Attendee } from '../types';

const Attendees: React.FC = () => {
  const [attendees, setAttendees] = useState<Attendee[]>([]);
  const [tournament] = useTournament();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchAttendees = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await api<{ attendees: Attendee[] }>(`/api/attendees?tournament=${tournament}`);
      setAttendees(data.attendees || []);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchAttendees();
  }, [tournament]);

  if (loading) return <LoadingSpinner />;

  return (
    <div className="page-container">
      <h1>Attendees ({attendees.length})</h1>
      {error && <ErrorMessage message={error} />}
      <DataTable
        data={attendees}
        columns={[
          { key: 'gamerTag', label: 'Gamer Tag' },
          { 
            key: 'name', 
            label: 'Name',
            render: (a) => `${a.firstName} ${a.lastName}`
          }
        ]}
        keyExtractor={(a) => a.id}
      />
    </div>
  );
};

export default Attendees;
